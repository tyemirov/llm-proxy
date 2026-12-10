// @ts-check
import {expect,test} from '@playwright/test';
import {openBillingHistory,prepareManagementPage} from './authenticatedManagementPage.mjs';
import {localManagementProfile,startLocalManagementStack} from './localManagementStack.mjs';
import {startPaddleProtocolFixture} from './paddleProtocolFixture.mjs';

let stack,processor;
test.beforeAll(async()=>{
  processor=await startPaddleProtocolFixture();
  stack=await startLocalManagementStack('frontend',{payments:processor.config});
});
test.afterAll(async()=>{try{if(stack)await stack.stop();}finally{if(processor)await processor.stop();}});

test('funding history and receipts follow verified payments and refund holds through the normal runtime',async({page,context})=>{
  const headers=await prepareManagementPage(page,context,stack);
  await page.goto(stack.frontendOrigin);
  await page.getByRole('button',{name:'Sign in with Google',exact:true}).click();
  await page.getByRole('button',{name:'Set up prepaid balance',exact:true}).click();
  const payments=page.getByRole('region',{name:'Funding history',exact:true});
  const available=page.locator('[data-funds-value="available_cents"]');
  await expect(available).toHaveText('$0.00');
  const billing=await (await context.request.get(`${stack.llmProxyOrigin}/api/management/billing-accounts`,{headers})).json();
  const root=`${stack.llmProxyOrigin}/api/management/billing-accounts/${billing.billing_accounts[0].id}`;
  const orderState=async id=>(await (await context.request.get(root+`/funding-orders/${id}`,{headers})).json()).state;
  const created=await context.request.post(root+'/funding-orders',{headers:{...headers,'Idempotency-Key':'browser-funding-history'},data:{offer_code:'five'}});
  expect(created.status()).toBe(201);
  const order=await created.json();
  await expect.poll(async()=>processor.transactions.length).toBe(1);
  await expect.poll(()=>orderState(order.id)).toBe('pending');
  await page.reload();
  await openBillingHistory(page);
  const row=payments.locator(`[data-payment-order="${order.id}"]`);
  await expect(row).toContainText('Pending · $5.00 account credit');
  const completed=processor.complete(order.id);
  // Browser return information cannot post funds.
  await page.goto(stack.frontendOrigin+'/?payment=success');
  await expect(available).toHaveText('$0.00');
  await processor.event(stack.llmProxyOrigin,'transaction.completed',completed);
  await expect.poll(()=>orderState(order.id)).toBe('paid');
  await page.reload();
  await expect(available).toHaveText('$5.00');
  await openBillingHistory(page);
  await expect(row).toContainText('Paid');
  const viewReceipt=()=>row.getByRole('button',{name:'View receipt',exact:true}).click();
  const receipt=payments.getByRole('region',{name:'Payment receipt',exact:true});
  await viewReceipt();
  for(const fact of ['INV-BROWSER-1','Original payment: $5.50','Original tax: $0.50','Account credit: $5.00'])await expect(receipt).toContainText(fact);
  await processor.event(stack.llmProxyOrigin,'adjustment.created',processor.refund(order.id,'pending_approval',1));
  await expect.poll(async()=>(await (await context.request.get(root+'/balance',{headers})).json()).available_cents).toBe('300');
  await viewReceipt();
  await expect(receipt).toContainText('Pending credit reversal: $2.00');
  await page.reload();
  await expect(available).toHaveText('$3.00');
  await openBillingHistory(page);
  const activity=page.getByRole('region',{name:'Balance activity',exact:true});
  await expect(activity).toContainText('payment-adjustment:');
  await expect(activity.getByRole('alert')).toHaveCount(0);
  await processor.event(stack.llmProxyOrigin,'adjustment.updated',processor.refund(order.id,'approved',2));
  await expect.poll(()=>orderState(order.id)).toBe('partially_refunded');
  await page.reload();
  await openBillingHistory(page);
  await expect(row).toContainText('Partially refunded');
  await viewReceipt();
  for(const fact of ['Current payment: $3.30','Credit reversed: $2.00','Pending credit reversal: $0.00'])await expect(receipt).toContainText(fact);
  await context.route('https://customer-portal.paddle.com/browser-fixture?*',route=>route.fulfill({body:'<h1>Controlled Paddle invoice portal</h1>',contentType:'text/html'}));
  const popupPromise=page.waitForEvent('popup');
  await payments.getByRole('button',{name:'Paddle invoices',exact:true}).click();
  const popup=await popupPromise;
  await expect(popup.getByRole('heading')).toHaveText('Controlled Paddle invoice portal');
  await popup.close();
  expect(processor.portalCalls).toBe(1);
  // The history pages through the server's own cursors.
  for(let sequence=0;sequence<51;sequence++) {
    const response=await context.request.post(root+'/funding-orders',{headers:{...headers,'Idempotency-Key':`browser-page-${sequence}`},data:{offer_code:'five'}});
    expect(response.status()).toBe(201);
  }
  await page.reload();
  await openBillingHistory(page);
  const rows=payments.locator('[data-payment-order]');
  await expect(rows).toHaveCount(50);
  await payments.getByRole('button',{name:'Load more payments',exact:true}).click();
  await expect(rows).toHaveCount(52);
  await expect(payments.getByRole('button',{name:'Load more payments',exact:true})).toHaveCount(0);
  const ids=await rows.evaluateAll(elements=>elements.map(element=>element.getAttribute('data-payment-order')));
  expect(new Set(ids).size).toBe(52);
  expect(processor.failures).toEqual([]);
});


test('browser checkout keeps one order through a lost response and credits funds only after verified payment',async({page,context})=>{
  await prepareManagementPage(page,context,stack,localManagementProfile.secondOperatorEmail);
  await page.route('https://cdn.paddle.com/paddle/v2/paddle.js',route=>route.fulfill({path:'tests/blackbox/paddleBrowserFixture.js',contentType:'application/javascript'}));
  await page.goto(stack.frontendOrigin);
  await page.getByRole('button',{name:'Sign in with Google',exact:true}).click();
  await page.getByRole('button',{name:'Set up prepaid balance',exact:true}).click();
  const funding=page.getByRole('region',{name:'Add funds',exact:true});
  const available=page.locator('[data-funds-value="available_cents"]');
  const checkout=page.getByRole('dialog',{name:'Controlled Paddle checkout'});
  await funding.getByRole('button',{name:'Add funds',exact:true}).click();
  const headers={Origin:stack.frontendOrigin,'X-Requested-With':'XMLHttpRequest','X-TAuth-Tenant':localManagementProfile.tenantID};
  const billing=await (await context.request.get(`${stack.llmProxyOrigin}/api/management/billing-accounts`,{headers})).json();
  const root=`${stack.llmProxyOrigin}/api/management/billing-accounts/${billing.billing_accounts[0].id}`;
  let creations=0;const keys=[];
  // The server stores the first order but its response never reaches the browser.
  await page.route(root+'/funding-orders',async route=>{
    if(route.request().method()!=='POST')return route.continue();
    keys.push(route.request().headers()['idempotency-key']);
    expect(route.request().postDataJSON()).toEqual({offer_code:'five'});
    const response=await route.fetch();
    if(++creations===1)return route.abort('failed');
    return route.fulfill({response});
  });
  await funding.getByRole('button',{name:'Add $5.00',exact:true}).click();
  await expect(funding.getByRole('alert')).toBeVisible();
  await page.reload();
  await funding.getByRole('button',{name:'Retry funding request',exact:true}).click();
  await expect(checkout).toBeVisible();
  expect(keys).toHaveLength(2);expect(keys[0]).toBe(keys[1]);
  const orders=await allFundingOrders(context,root,headers);
  expect(orders).toHaveLength(1);
  const order=orders[0];
  expect(await page.evaluate(()=>({transactionId:window.paddleFixture.opened[0].transactionId,token:window.paddleFixture.token,environment:window.paddleFixture.environment})))
    .toEqual({transactionId:processor.transactions.find(item=>item.custom_data.funding_order_id===order.id).id,token:'test_browserfixture',environment:'sandbox'});
  await page.getByRole('button',{name:'Complete controlled checkout',exact:true}).click();
  await expect(funding).toContainText('Waiting for verified payment');
  await expect(available).toHaveText('$0.00');
  await processor.event(stack.llmProxyOrigin,'transaction.completed',processor.complete(order.id));
  await expect(funding).toContainText('Payment verified');
  await expect(available).toHaveText('$5.00');
  await expect(funding.getByRole('alert')).toHaveCount(0);
  await openBillingHistory(page);
  const history=page.getByRole('region',{name:'Funding history',exact:true});
  await expect(history).toContainText('Paid');
  // A repeated verified event credits nothing more.
  await processor.event(stack.llmProxyOrigin,'transaction.completed',processor.complete(order.id));
  await page.reload();
  await expect(available).toHaveText('$5.00');
  // A canceled payment fails its order and adds no funds.
  await funding.getByRole('button',{name:'Add funds',exact:true}).click();
  await funding.getByRole('button',{name:'Add $5.00',exact:true}).click();
  await expect(checkout).toBeVisible();
  await page.getByRole('button',{name:'Close controlled checkout',exact:true}).click();
  const unfinished=(await allFundingOrders(context,root,headers)).find(item=>item.state==='pending');
  await processor.event(stack.llmProxyOrigin,'transaction.canceled',processor.cancel(unfinished.id));
  await funding.getByRole('button',{name:'Check payment status',exact:true}).click();
  await expect(funding).toContainText('Payment failed.');
  await expect(available).toHaveText('$5.00');
  await openBillingHistory(page);
  await expect(history.locator(`[data-payment-order="${unfinished.id}"]`)).toContainText('Failed');
  await expect(history.getByRole('button',{name:'Continue payment',exact:true})).toHaveCount(0);
  expect(processor.failures).toEqual([]);
});


test('checkout link resumes the owned transaction after sign-in without another order and stays closed to another account',async({page,context})=>{
 const headers=await prepareManagementPage(page,context,stack);
 await page.route('https://cdn.paddle.com/paddle/v2/paddle.js',route=>route.fulfill({path:'tests/blackbox/paddleBrowserFixture.js',contentType:'application/javascript'}));
 await page.goto(stack.frontendOrigin);
 await page.getByRole('button',{name:'Sign in with Google',exact:true}).click();
 await expect(page).toHaveURL(/\/app\//);
 await expect.poll(async()=>(await context.request.get(`${stack.llmProxyOrigin}/api/management/billing-accounts`,{headers})).status()).toBe(200);
 // Use the normal API to retain an order before the customer follows its checkout link.
 let billing=await (await context.request.get(`${stack.llmProxyOrigin}/api/management/billing-accounts`,{headers})).json();
 if(!billing.billing_accounts.length) {
  await page.getByRole('button',{name:'Set up prepaid balance',exact:true}).click();
  await expect(page.getByRole('region',{name:'Add funds',exact:true})).toBeVisible();
  billing=await (await context.request.get(`${stack.llmProxyOrigin}/api/management/billing-accounts`,{headers})).json();
 }
 const root=`${stack.llmProxyOrigin}/api/management/billing-accounts/${billing.billing_accounts[0].id}`;
 const created=await context.request.post(root+'/funding-orders',{headers:{...headers,'Idempotency-Key':'checkout-link-resume'},data:{offer_code:'five'}});
 expect(created.status()).toBe(201);
 const order=await created.json();
 await expect.poll(async()=>(await (await context.request.get(root+`/funding-orders/${order.id}`,{headers})).json()).state).toBe('pending');
 const transaction=processor.transactions.find(item=>item.custom_data.funding_order_id===order.id);
 const orderIDs=(await allFundingOrders(context,root,headers)).map(order=>order.id).sort();
 // Leave the app before signing out: a live app that loses its session returns to the public page,
 // and that navigation would abort the checkout-link navigation below.
 await page.goto('about:blank');
 await context.clearCookies();
 await page.goto(`${stack.frontendOrigin}/?funding_order_id=${order.id}&_ptxn=${transaction.id}`);
 await expect(page).not.toHaveURL(/_ptxn=|funding_order_id=/);
 await expect(page.getByRole('button',{name:'Sign in with Google',exact:true})).toBeVisible();
 await page.getByRole('button',{name:'Sign in with Google',exact:true}).click();
 await expect(page.getByRole('dialog',{name:'Controlled Paddle checkout'})).toBeVisible();
 expect(await page.evaluate(()=>window.paddleFixture.opened.map(item=>item.transactionId))).toEqual([transaction.id]);
 expect((await allFundingOrders(context,root,headers)).map(order=>order.id).sort()).toEqual(orderIDs);
 await expect(page.locator('[data-funds-value="available_cents"]')).toBeVisible();
 await page.getByRole('button',{name:'Close controlled checkout',exact:true}).click();
 // A second authenticated account cannot resolve the original account's order.
 await page.goto('about:blank');
 await context.clearCookies();
 await prepareManagementPage(page,context,stack,localManagementProfile.secondOperatorEmail);
 await page.goto(stack.frontendOrigin);
 await page.getByRole('button',{name:'Sign in with Google',exact:true}).click();
 await expect(page).toHaveURL(/\/app\//);
 await expect.poll(async()=>(await context.request.get(`${stack.llmProxyOrigin}/api/management/billing-accounts`,{headers})).status()).toBe(200);
 const other=await (await context.request.get(`${stack.llmProxyOrigin}/api/management/billing-accounts`,{headers})).json();
 if(!other.billing_accounts.length)await page.getByRole('button',{name:'Set up prepaid balance',exact:true}).click();
 await expect(page.getByRole('region',{name:'Add funds',exact:true})).toBeVisible();
 await page.goto(`${stack.frontendOrigin}/app/?funding_order_id=${order.id}&_ptxn=${transaction.id}`);
 const foreignFunding=page.getByRole('region',{name:'Add funds',exact:true});
 await expect(foreignFunding).toBeVisible();await expect(foreignFunding).toHaveAttribute('aria-busy','false');
 expect(await page.evaluate(()=>window.paddleFixture?.opened || [])).toEqual([]);
 await openBillingHistory(page);
 await expect(page.getByRole('region',{name:'Funding history',exact:true})).toBeVisible();
 await expect(page.locator(`[data-payment-order="${order.id}"]`)).toHaveCount(0);
 const foreignRoot=`${stack.llmProxyOrigin}/api/management/billing-accounts/${(await (await context.request.get(`${stack.llmProxyOrigin}/api/management/billing-accounts`,{headers})).json()).billing_accounts[0].id}`;
 expect((await context.request.get(foreignRoot+`/funding-orders/${order.id}`,{headers})).status()).toBe(404);
 expect((await context.request.get(foreignRoot+`/funding-orders/${order.id}/checkout`,{headers})).status()).toBe(404);
 expect(processor.failures).toEqual([]);
});

async function allFundingOrders(context,root,headers) {
 const orders=[],cursors=new Set();let cursor='';
 do {
  const url=new URL(root+'/funding-orders');url.searchParams.set('limit','50');
  if(cursor)url.searchParams.set('cursor',cursor);
  const response=await context.request.get(url.href,{headers});expect(response.status()).toBe(200);
  const page=await response.json();expect(Array.isArray(page.orders)).toBeTruthy();
  orders.push(...page.orders);
  cursor=page.next_cursor;expect(typeof cursor).toBe('string');
  if(cursor) {expect(cursors.has(cursor)).toBeFalsy();cursors.add(cursor);}
 } while(cursor);
 const ids=orders.map(order=>order.id);expect(new Set(ids).size).toBe(ids.length);
 return orders;
}
