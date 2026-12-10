// @ts-check
import {expect, test} from '@playwright/test';
import {openBillingHistory,prepareManagementPage} from './authenticatedManagementPage.mjs';
import {localManagementProfile, startLocalManagementStack} from './localManagementStack.mjs';

let stack;
test.beforeAll(async()=>{stack=await startLocalManagementStack('frontend', {
  adminEmails:[localManagementProfile.secondOperatorEmail],
  hosted:{offerings:[
    {provider:'openai',model:'gpt-6.2-sol',operation:'text',maximum_attempts:1,conditions:{billing_mode:'standard',service_tier:'standard'}},
    {provider:'elevenlabs',operation:'audio_alignment',maximum_attempts:1},
    {provider:'elevenlabs',operation:'pronunciation_dictionary_creation',maximum_attempts:1},
  ]},
});});
test.afterAll(async()=>{if(stack)await stack.stop();});

test('hosted onboarding creates tenant access without provider credentials', async({page, context, browser})=>{
  const headers=await prepareManagementPage(page,context,stack);
  await page.goto(stack.frontendOrigin);
  await page.getByRole('button',{name:'Sign in with Google',exact:true}).click();
  const dashboard=page.locator('connection-dashboard');
  const hosted=dashboard.getByRole('region',{name:'Prepaid provider access',exact:true});
  await hosted.getByRole('button',{name:'Set up prepaid balance',exact:true}).click();
  await expect(hosted).toHaveText('No providers accept prepaid balance yet.');
  const funds=dashboard.getByRole('region',{name:'Prepaid balance',exact:true});
  await expect(funds.locator('[data-funds-value="available_cents"]')).toHaveText('$0.00');
  const tenantLimit=funds.getByRole('region',{name:'Tenant spending limit',exact:true});
  const limitInput=tenantLimit.getByLabel('Limit in USD');
  const saveLimit=tenantLimit.getByRole('button',{name:'Save limit',exact:true});
  await expect(tenantLimit).toContainText('No tenant limit');
  await limitInput.fill('12.34');
  await saveLimit.click();
  await expect(tenantLimit).toContainText('Remaining allowance: $12.34');
  await page.reload();
  await expect(limitInput).toHaveValue('12.34');
  await openBillingHistory(page);
  const activity=page.getByRole('region',{name:'Balance activity',exact:true});
  await expect(activity).toContainText('No reservations yet.');
  await expect(activity).toContainText('No ledger entries yet.');
  await page.getByRole('button',{name:'Connections and usage',exact:true}).click();
  await expect(limitInput).toHaveValue('12.34');
  const base=`${stack.llmProxyOrigin}/api/management`;
  const account=await (await context.request.get(`${base}/account`,{headers})).json();
  const billing=await (await context.request.get(`${base}/billing-accounts`,{headers})).json();
  const journal=await page.evaluate(async billingID=>{
    const client=await import('/assets/llm-proxy/js/core/backendClient.js');
    return client.fetchJournalRequests(billingID);
  },billing.billing_accounts[0].id);
  expect(journal).toEqual({requests:[],next_cursor:''});
  const tenant=account.tenants[0].id;
  const limitURL=`${base}/billing-accounts/${billing.billing_accounts[0].id}/tenant-limits/${tenant}`;
  const priorLimit=await (await context.request.get(limitURL,{headers})).json();
  const otherTab=await context.request.put(limitURL,{headers,data:{limit_cents:'456',revision:priorLimit.revision}});
  expect(otherTab.status()).toBe(200);
  await limitInput.fill('7.89');
  await saveLimit.click();
  await expect(tenantLimit.getByRole('alert')).toContainText('The limit changed in another session.');
  await expect(limitInput).toHaveValue('4.56');
  const foreignOrigin=await context.request.put(limitURL,{headers:{...headers,Origin:'https://foreign.example'},data:{limit_cents:null,revision:priorLimit.revision+1}});
  expect(foreignOrigin.status()).toBe(403);
  await tenantLimit.getByRole('button',{name:'Remove limit',exact:true}).click();
  await expect(tenantLimit).toContainText('No tenant limit');
  const operator=await browser.newContext();
  try {
    const login=await operator.request.post(`${stack.tAuthOrigin}/auth/password/login`,{headers,data:{email:localManagementProfile.secondOperatorEmail,password:localManagementProfile.operatorPassword}});
    expect(login.ok()).toBeTruthy();
    const foreignAccount=await operator.request.get(limitURL,{headers});
    expect(foreignAccount.status()).toBe(404);
    const provision=async(path, data)=>{
      const response=await operator.request.post(base+path,{headers:{...headers,'Idempotency-Key':crypto.randomUUID()},data});
      expect(response.status(),await response.text()).toBe(201);
      return response.json();
    };
    const activeGrant=async provider=>{
      const listed=await (await context.request.get(`${base}/hosted-access-grants`,{headers})).json();
      const grant=listed.hosted_access_grants.find(entry=>entry.provider===provider&&entry.state==='active');
      expect(grant,`active ${provider} grant`).toBeTruthy();
      return grant;
    };
    const platform=await provision('/platform-connections',{name:'Browser hosted',provider:'openai',fields:{api_key:'sk-private-platform-browser'}});
    await page.reload();
    const card=hosted.locator('[data-prepaid-provider="openai"]');
    await expect(card).toContainText('gpt-6.2-sol');
    await card.getByRole('button',{name:'Use prepaid balance'}).click();
    await expect(card).toContainText('Uses prepaid balance');
    const grant=await activeGrant('openai');
    expect(grant.tenant_id).toBe(tenant);
    await dashboard.getByRole('button',{name:'API access',exact:true}).click();
    await page.getByRole('dialog').getByRole('button',{name:'Create API key',exact:true}).click();
    await expect(page.getByRole('dialog').getByLabel('Tenant API key')).toHaveValue(/^llmp_/);
    await page.getByRole('button',{name:'Close dialog',exact:true}).click();
    const accessURL=`${base}/billing-accounts/${billing.billing_accounts[0].id}/prepaid-access`;
    const ownerSuspension=await context.request.patch(accessURL,{headers,data:{revision:1,state:'suspended',reason:'Browser suspension'}});
    expect(ownerSuspension.status()).toBe(403);
    const suspension=await operator.request.patch(accessURL,{headers,data:{revision:1,state:'suspended',reason:'Browser suspension'}});
    expect(suspension.status()).toBe(200);
    expect((await (await context.request.get(accessURL,{headers})).json()).state).toBe('suspended');
    await page.reload();
    await expect(card).toContainText('Uses prepaid balance');
    await card.getByRole('button',{name:'Stop using prepaid balance'}).click();
    await page.getByRole('dialog').getByRole('button',{name:'Confirm',exact:true}).click();
    await expect(card).not.toContainText('Uses prepaid balance');
    await expect(card.getByRole('button',{name:'Use prepaid balance'})).toBeVisible();
    const resumed=await operator.request.patch(accessURL,{headers,data:{revision:2,state:'active',reason:'Browser resume'}});
    expect(resumed.status()).toBe(200);
    await expect(dashboard).not.toContainText(platform.id);
    await expect(dashboard).not.toContainText('sk-private-platform-browser');
    const servicePlatform=await provision('/platform-connections',{name:'Browser hosted services',provider:'elevenlabs',fields:{api_key:'local-eleven-key'}});
    await page.reload();
    const serviceCard=hosted.locator('[data-prepaid-provider="elevenlabs"]');
    await expect(serviceCard).toContainText('audio_alignment');
    await serviceCard.getByRole('button',{name:'Use prepaid balance'}).click();
    await expect(serviceCard).toContainText('Uses prepaid balance');
    await activeGrant('elevenlabs');
    await expect(dashboard).not.toContainText(servicePlatform.id);
    await expect(dashboard).not.toContainText('local-eleven-key');
  } finally { await operator.close(); }
});
