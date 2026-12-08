// @ts-check
import {expect,test} from '@playwright/test';
import {prepareManagementPage} from './authenticatedManagementPage.mjs';
import {localManagementProfile,startLocalManagementStack} from './localManagementStack.mjs';
import {startPaddleProtocolFixture} from './paddleProtocolFixture.mjs';

let stack,processor;
test.beforeAll(async()=>{
  processor=await startPaddleProtocolFixture();
  stack=await startLocalManagementStack('frontend',{
    adminEmails:[localManagementProfile.secondOperatorEmail],payments:processor.config,
    hosted:{offerings:[{provider:'openai',model:'gpt-6.2-sol',operation:'text',maximum_attempts:1,conditions:{billing_mode:'standard',service_tier:'standard'}}]},
    configureCatalog(catalog) {
      const offering=catalog.providers.find(provider=>provider.id==='openai').offerings.find(offering=>offering.model==='gpt-6.2-sol');
      offering.output_token_limit=10;
      offering.limits=[{id:'input_tokens',value:10,unit:'tokens'},{id:'output_tokens',value:10,unit:'tokens'}];
      offering.prices=[{operation:'text',available:true,source:'https://example.com/controlled-rates',last_verified:'2026-09-23',rates:['input_tokens','output_tokens','prompt_cache_read_tokens'].map(component=>({component,currency:'USD',rate:'2000',unit:'USD/1M_tokens',conditions:{billing_mode:'standard',service_tier:'standard',effective_from:'2026-09-01T00:00:00Z',...(component==='prompt_cache_read_tokens'?{cache_class:'read'}:{})}}))}];
    },
    responses:{id:'funded-browser-result',status:'completed',output_text:'Funded browser answer',usage:{input_tokens:2,output_tokens:3,total_tokens:5,input_tokens_details:{cached_tokens:0},output_tokens_details:{reasoning_tokens:0}}},
  });
});
test.afterAll(async()=>{try{if(stack)await stack.stop();}finally{if(processor)await processor.stop();}});

/** @param {'row'|'wrap'} layout @param {...import('@playwright/test').Locator} controls */
async function expectControlLayout(layout, ...controls) {
  const boxes = await Promise.all(controls.map(control => control.boundingBox()));
  if (boxes.some(box => !box)) throw new Error('Expected visible dashboard row controls');
  for (let index = 1; index < boxes.length; index++) {
    const previous = /** @type {NonNullable<typeof boxes[number]>} */ (boxes[index - 1]);
    const current = /** @type {NonNullable<typeof boxes[number]>} */ (boxes[index]);
    if (layout === 'wrap' && current.y >= previous.y + previous.height - 1) continue;
    expect(Math.abs(current.y + current.height / 2 - previous.y - previous.height / 2)).toBeLessThanOrEqual(1);
    expect(current.x).toBeGreaterThanOrEqual(previous.x + previous.width - 1);
  }
}

test('a customer funds hosted access and reads the real settled charge',async({page,context,browser})=>{
  await page.clock.install();
  const headers=await prepareManagementPage(page,context,stack);
  await page.route('https://cdn.paddle.com/paddle/v2/paddle.js',route=>route.fulfill({path:'tests/blackbox/paddleBrowserFixture.js',contentType:'application/javascript'}));
  await page.goto(stack.frontendOrigin);
  await page.getByRole('button',{name:'Sign in with Google',exact:true}).click();
  await page.getByRole('button',{name:'Set up prepaid balance',exact:true}).click();
  const funds = page.getByRole('region', {name:'Prepaid balance',exact:true});
  const funding = page.getByRole('region', {name:'Add funds',exact:true});
  const journal = page.getByRole('region', {name:'Usage journal',exact:true});
  const limitInput = funds.getByLabel('Limit in USD', {exact:true});
  const saveLimit = funds.getByRole('button',{name:'Save limit',exact:true});
  const removeLimit = funds.getByRole('button',{name:'Remove limit',exact:true});
  const viewFinancialHistory = funds.getByRole('button',{name:'View financial history',exact:true});
  const totals = funds.locator('.funds-totals dd');
  const metrics = page.locator('usage-metrics > usage-card');
  await expect(limitInput).toBeVisible();
  await expect(page.locator('usage-journal')).toBeAttached();
  await expect(page.locator('usage-journal')).toBeHidden();
  await expect(totals).toHaveCount(5);
  await expect(metrics).toHaveCount(4);
  for (const [width, metricColumns] of [[467, 3], [320, 2], [1280, 4]]) {
    await page.setViewportSize({width,height:554});
    const controlLayout = width === 320 ? 'wrap' : 'row';
    await expectControlLayout(controlLayout, limitInput, saveLimit, viewFinancialHistory);
    await expectControlLayout(controlLayout, funding.getByRole('heading',{name:'Add funds',exact:true}), funding.getByRole('button',{name:'Choose funding amount',exact:true}));
    await expectControlLayout(controlLayout, ...await totals.all());
    const metricLayout = await metrics.evaluateAll(cards => {
      const bounds = cards.map(card => card.getBoundingClientRect());
      return {columns:new Set(bounds.map(card => card.x)).size, rows:new Set(bounds.map(card => card.y)).size};
    });
    expect(metricLayout).toEqual({columns:metricColumns, rows:Math.ceil(4/metricColumns)});
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width);
  }
  await page.setViewportSize({width:320,height:554});
  await limitInput.fill('10.00');
  await saveLimit.click();
  await expect(removeLimit).toBeEnabled();
  await expectControlLayout('wrap', limitInput, saveLimit, removeLimit, viewFinancialHistory);
  await limitInput.focus();
  for (const action of [saveLimit, removeLimit, viewFinancialHistory]) {
    await page.keyboard.press('Tab');
    await expect(action).toBeFocused();
  }
  await removeLimit.click();
  await expect(funds.getByText('No tenant limit',{exact:true})).toBeVisible();
  const base=stack.llmProxyOrigin+'/api/management';
  const account=await (await context.request.get(base+'/account',{headers})).json();
  const billing=await (await context.request.get(base+'/billing-accounts',{headers})).json();
  const accountID=billing.billing_accounts[0].id,tenantID=account.tenants[0].id,root=base+'/billing-accounts/'+accountID;
  const operator=await browser.newContext();
  try {
    const login=await operator.request.post(stack.tAuthOrigin+'/auth/password/login',{headers,data:{email:localManagementProfile.secondOperatorEmail,password:localManagementProfile.operatorPassword}});
    expect(login.ok()).toBeTruthy();
    const provision=async(path,data)=>{
      const response=await operator.request.post(base+path,{headers:{...headers,'Idempotency-Key':crypto.randomUUID()},data});
      expect(response.status(),await response.text()).toBe(201);return response.json();
    };
    const platform=await provision('/platform-connections',{name:'Controlled hosted account',provider:'openai',fields:{api_key:'sk-private-hosted-service'}});
    const catalog=await (await context.request.get(stack.llmProxyOrigin+'/api/public/capabilities')).json();
    const grant=await provision('/hosted-access-grants',{billing_account_id:accountID,tenant_id:tenantID,platform_connection_id:platform.id,catalog_revision:catalog.revision,offerings:[{model:'gpt-6.2-sol',operations:['text']}],reason:'Controlled complete service acceptance'});
    const hosted=page.getByRole('region',{name:'Prepaid provider access',exact:true});
    await page.clock.fastForward(30_001);
    const card=hosted.locator(`[data-hosted-grant="${grant.id}"]`);
    await card.getByRole('button',{name:'Use provider access',exact:true}).click();
    await expect(card).toContainText('Assigned');
    const defaultSelector = card.getByLabel('Prepaid text model',{exact:true});
    const saveDefault = card.getByRole('button',{name:'Use as prepaid text default',exact:true});
    await expect(defaultSelector).toBeVisible();
    await expectControlLayout('wrap', defaultSelector, saveDefault);
    await defaultSelector.selectOption('gpt-6.2-sol');
    await saveDefault.click();
    await expect(card).toContainText('Current text default: gpt-6.2-sol');
    await page.reload();
    await expect(card.getByLabel('Prepaid text model',{exact:true})).toHaveValue('gpt-6.2-sol');
    await expect(card).toContainText('Current text default: gpt-6.2-sol');
    await page.getByRole('button',{name:'API access',exact:true}).click();
    await page.getByRole('dialog').getByRole('button',{name:'Create API key',exact:true}).click();
    const key=await page.getByRole('dialog').getByLabel('Tenant API key').inputValue();
    await expect(page.getByRole('dialog')).toContainText('Idempotency-Key');
    await page.getByRole('button',{name:'Close dialog',exact:true}).click();
    const callsBefore=stack.providerRequests.length;
    const request=async(idempotencyKey='funded-browser-request')=>context.request.post(stack.llmProxyOrigin+'/v1/responses',{headers:{Authorization:'Bearer '+key,'Idempotency-Key':idempotencyKey},data:{model:'openai/gpt-6.2-sol',input:'Hello',max_output_tokens:10}});
    const denied=await request();
    expect(denied.status(),await denied.text()).toBe(402);
    expect(stack.providerRequests).toHaveLength(callsBefore);
    const assertUsageStatus=async(status,label)=>{
      await page.clock.fastForward(30_001);
      await expect(page.locator('usage-failure-status').filter({hasText:String(status)})).toContainText(label);
      await page.getByRole('button',{name:/failed requests?/}).click();
      const failures=page.getByRole('dialog',{name:'Failed request details',exact:true});
      await expect(failures.locator('usage-failure-row').filter({hasText:`${status} ${label}`})).toBeVisible();
      await expect(failures.getByRole('alert')).not.toBeVisible();
      await failures.getByRole('button',{name:'Close failed request details',exact:true}).click();
    };
    await assertUsageStatus(402,'Payment required');
    await funding.getByRole('button',{name:'Choose funding amount',exact:true}).click();
    await page.setViewportSize({width:467,height:554});
    const addFundsButton = funding.getByRole('button',{name:'Add $5.00',exact:true});
    await expect(addFundsButton).toBeVisible();
    await expectControlLayout('row', funding.getByRole('heading',{name:'Add funds',exact:true}), addFundsButton);
    await addFundsButton.click();
    await expect(page.getByRole('dialog',{name:'Controlled Paddle checkout'})).toBeVisible();
    const orders=await (await context.request.get(root+'/funding-orders',{headers})).json();
    expect(orders.orders).toHaveLength(1);
    await page.getByRole('button',{name:'Complete controlled checkout',exact:true}).click();
    await expect(page.locator('[data-funds-value="available_cents"]')).toHaveText('$0.00');
    await processor.event(stack.llmProxyOrigin,'transaction.completed',processor.complete(orders.orders[0].id));
    await expect(funding).toContainText('Payment verified');
    await expect(page.locator('[data-funds-value="available_cents"]')).toHaveText('$5.00');
    for(let count=0;count<2;count++) {
      const result=await request();expect(result.status(),`${await result.text()}\n${stack.serviceOutput()}`).toBe(200);
      expect(await result.json()).toMatchObject({output:[{type:'message',content:[{type:'output_text',text:'Funded browser answer'}]}]});
    }
    expect(stack.providerRequests).toHaveLength(callsBefore+1);
    expect(stack.providerRequests.at(-1).authorization).toBe('Bearer sk-private-hosted-service');
    await expect.poll(async()=>(await (await context.request.get(root+'/balance',{headers})).json()).posted_cents).toBe('499');
    const balance=await (await context.request.get(root+'/balance',{headers})).json();
    expect(balance).toMatchObject({posted_cents:'499',available_cents:'499',reserved_cents:'0',unsettled_fraction:{numerator:'3',denominator:'1000'}});
    await page.clock.fastForward(30_001);
    await expect(page.locator('[data-funds-value="available_cents"]')).toHaveText('$4.99');
    await page.clock.fastForward(30_001);
    await expect(journal.locator('[data-journal-request]')).toHaveCount(1);
    for (const [width, controlLayout] of [[320, 'wrap'], [1280, 'row'], [467, 'row']]) {
      await page.setViewportSize({width,height:554});
      await expectControlLayout(controlLayout, journal.getByRole('heading',{name:'Usage journal',exact:true}), journal.getByRole('button',{name:'Load charges',exact:true}));
    }
    const viewRequest = journal.getByRole('button',{name:'View request',exact:true});
    await expectControlLayout('row', viewRequest.locator('..').locator('.cw-facts'), viewRequest);
    await viewRequest.click();
    const summary=journal.getByRole('region',{name:'Request charges',exact:true});
    await expect(summary).toContainText('Provider cost: $0.01');
    await expect(summary).toContainText('Customer charge: $0.013');
    await expect(summary).toContainText('Net charge: $0.013');
    await journal.getByRole('button',{name:'Load charges',exact:true}).click();
    const charges=journal.getByRole('region',{name:'Itemized charges',exact:true});
    await expect(charges.locator('[data-charge-id]')).toHaveCount(1);
    await expect(charges).toContainText('Customer charge: $0.013');
    const requestID=await journal.locator('[data-journal-request]').getAttribute('data-journal-request');
    for(const credit of [
      {id:'browser-partial',numerator:'3',credits:'$0.003',net:'$0.01'},
      {id:'browser-rest',numerator:'10',credits:'$0.013',net:'$0.00'},
    ]) {
      const credited=await operator.request.put(root+'/requests/'+requestID+'/funds-credits/'+credit.id,{
        headers,data:{credit:{numerator:credit.numerator,denominator:'1000'},reason:'approved_correction',evidence_reference:'controlled-browser-review'},
      });
      expect(credited.status(),await credited.text()).toBe(200);
      await journal.getByRole('button',{name:'View request',exact:true}).click();
      await expect(summary).toContainText('Credits: '+credit.credits);
      await expect(summary.getByText('Net charge: '+credit.net,{exact:true})).toBeVisible();
      await expect(summary).toContainText('Provider cost: $0.01');
      await expect(summary).toContainText('Customer charge: $0.013');
    }
    await page.clock.fastForward(30_001);
    await expect(charges).toContainText('Customer charge: $0.013');
    await page.clock.fastForward(30_001);
    await expect(page.locator('[data-funds-value="available_cents"]')).toHaveText('$5.00');
    expect(stack.providerRequests).toHaveLength(callsBefore+1);
    const history=page.getByRole('region',{name:'Funding history',exact:true});
    const receiptButton=history.getByRole('button',{name:'View receipt',exact:true});
    await expect(receiptButton).toBeEnabled();
    await expectControlLayout('row', receiptButton.locator('..').locator('.cw-facts'), receiptButton);
    const fundingOrdersURL=root+'/funding-orders?*';
    let responseHeld=false;
    const releaseHistory=Promise.withResolvers();
    const holdHistory=async route=>{
      const response=await route.fetch();
      responseHeld=true;
      await releaseHistory.promise;
      return route.fulfill({response});
    };
    await page.route(fundingOrdersURL,holdHistory);
    try {
      await expect.poll(async()=>{
        if(!responseHeld) await page.clock.fastForward(30_001);
        return responseHeld;
      }).toBe(true);
      await expect(history).toHaveAttribute('aria-busy','true');
      await expect(receiptButton).toBeDisabled();
    } finally {
      releaseHistory.resolve();
      await page.unroute(fundingOrdersURL,holdHistory);
    }
    await expect(history).toHaveAttribute('aria-busy','false');
    await expect(receiptButton).toBeEnabled();
    const receiptURL=root+'/funding-orders/'+orders.orders[0].id+'/receipt';
    const [receiptResponse]=await Promise.all([
      page.waitForResponse(receiptURL),
      receiptButton.click(),
    ]);
    expect(receiptResponse.status()).toBe(200);
    await expect(history.getByRole('region',{name:'Payment receipt',exact:true})).toContainText('Account credit: $5.00');
    const chargeID=await charges.locator('[data-charge-id]').getAttribute('data-charge-id');
    const foreign=await operator.request.get(root+'/charges/'+chargeID,{headers});
    expect(foreign.status()).toBe(404);
    const suspension=await operator.request.patch(base+'/hosted-access-grants/'+grant.id,{headers,data:{revision:1,state:'suspended',reason:'Stop new hosted work'}});
    expect(suspension.status(),await suspension.text()).toBe(200);
    const suspendedProfile=await context.request.get(base+'/tenants/'+tenantID,{headers});
    expect(suspendedProfile.status(),await suspendedProfile.text()).toBe(200);
    expect(await suspendedProfile.json()).toMatchObject({tenant:{defaults:{provider:'openai',model:'gpt-6.2-sol'}}});
    const suspendedRequest=await request('suspended-browser-request');
    expect(suspendedRequest.status(),await suspendedRequest.text()).toBe(403);
    expect(stack.providerRequests).toHaveLength(callsBefore+1);
    await assertUsageStatus(403,'Forbidden');
    for(const width of [1440,390,320]) {
      await page.setViewportSize({width,height:1000});
      await expect(summary).toBeVisible();await expect(charges).toBeVisible();
      expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBeTruthy();
    }
    expect(processor.failures).toEqual([]);
  } finally {await operator.close();}
});
