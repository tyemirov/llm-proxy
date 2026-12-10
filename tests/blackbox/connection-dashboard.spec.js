// @ts-check
import {expect,test} from '@playwright/test';
import {prepareManagementPage} from './authenticatedManagementPage.mjs';
import {startLocalManagementStack} from './localManagementStack.mjs';
import {startDictatorProtocolFixture} from './dictatorProtocolFixture.mjs';

let stack;
test.beforeAll(async()=>{stack=await startLocalManagementStack();});
test.afterAll(async()=>{if(stack)await stack.stop();});

test('account connection dashboard verifies provider connections, links Social Threader explicitly, and preserves tenant defaults',async({page,context})=>{
 page.setDefaultTimeout(10000);
 const errors=[];page.on('pageerror',error=>errors.push(error.message));
 await prepareManagementPage(page,context,stack);
 await page.route('https://fonts.googleapis.com/css2?*',route=>route.fulfill({body:'',contentType:'text/css'}));
 // One connection per page makes every inventory read follow the real cursor contract.
 await page.route('**/api/management/connections{,?*}',route=>{
  if(route.request().method()!=='GET')return route.continue();
  const url=new URL(route.request().url());url.searchParams.set('limit','1');
  return route.continue({url:url.href});
 });
 const defaultsSaved=response=>response.request().method()==='PUT' && response.url().endsWith('/defaults');
 await page.goto(`${stack.frontendOrigin}/`);
 await page.getByRole('button',{name:'Sign in with Google',exact:true}).click();
 await expect(page).toHaveURL(`${stack.frontendOrigin}/app/`);
 const dashboard=page.locator('connection-dashboard');
 const connection=name=>dashboard.locator('[data-connection-node]').filter({hasText:name});

 // The first creation response is lost after the real backend stores the connection; the retry replays it.
 const creationKeys=[];
 let loseCreationResponse=true;
 await page.route('**/api/management/connections',async route=>{
  if(route.request().method()!=='POST')return route.fallback();
  creationKeys.push(route.request().headers()['idempotency-key']);
  if(!loseCreationResponse)return route.fallback();
  loseCreationResponse=false;
  const response=await route.fetch();
  expect(response.status()).toBe(201);
  return route.abort('failed');
 });
 await dashboard.getByRole('button',{name:'Create connection',exact:true}).click();
 let dialog=page.getByRole('dialog');
 await dialog.getByLabel('Connection name').fill('Production');
 await dialog.getByLabel('Provider',{exact:true}).selectOption('openai');
 await dialog.getByLabel('OpenAI API key',{exact:true}).fill('sk-dashboard-key');
 await dialog.getByRole('button',{name:'Create connection',exact:true}).click();
 await expect(dialog.getByRole('alert')).toBeVisible();
 await dialog.getByRole('button',{name:'Create connection',exact:true}).click();
 await expect(dialog).not.toBeVisible();
 await page.unroute('**/api/management/connections');
 expect(creationKeys).toHaveLength(2);
 expect(creationKeys[0]).toBeTruthy();
 expect(creationKeys[1]).toBe(creationKeys[0]);
 const production=connection('Production');
 await expect(production).toContainText('Connected');
 await expect(dashboard.locator('[data-connection-node]')).toHaveCount(1);
 await expect(dashboard).not.toContainText('sk-dashboard-key');

 await dashboard.getByRole('button',{name:'Create tenant',exact:true}).click();
 dialog=page.getByRole('dialog');
 await dialog.getByLabel('Tenant name').fill('Social Threader');
 await dialog.getByRole('button',{name:'Create tenant',exact:true}).click();
 await expect(dialog).not.toBeVisible();
 await expect(dashboard.locator('[data-tenant][aria-pressed=true]')).toContainText('Social Threader');
 await production.getByRole('button',{name:'Connect',exact:true}).click();
 await expect(production).toContainText('Used by 2 tenants');
 const textModel=dashboard.locator('[data-model="gpt-6.2-sol"]');
 await expect(textModel.getByText('★ Tenant default',{exact:true})).toBeVisible();

 await textModel.click();
 const tenantPrompt=dashboard.getByRole('textbox',{name:'Tenant system prompt',exact:true});
 const providerPrompt=dashboard.getByRole('textbox',{name:'Provider system prompt for Social Threader',exact:true});
 await dashboard.locator('summary').filter({hasText:'Tenant system prompt'}).click();
 await dashboard.locator('summary').filter({hasText:'Provider system prompt for Social Threader'}).click();
 await providerPrompt.fill('Keep the provider draft.');
 const profileSave=page.waitForResponse(response=>response.request().method()==='PUT' && response.url().includes('/provider-profiles/openai'));
 await dashboard.getByRole('button',{name:'Save provider prompt',exact:true}).click();
 expect((await profileSave).status()).toBe(200);
 await expect(dashboard).toHaveAttribute('aria-busy','false');
 await tenantPrompt.fill('Keep answers concise.');
 const textSave=page.waitForResponse(defaultsSaved);
 await dashboard.getByRole('button',{name:'Use as default',exact:true}).click();
 expect((await (await textSave).json()).tenant.defaults).toMatchObject({provider:'openai',model:'gpt-6.2-sol',system_prompt:'Keep answers concise.'});
 await expect(dashboard).toHaveAttribute('aria-busy','false');

 await page.reload();
 await dashboard.locator('[data-tenant]').filter({hasText:'Social Threader'}).click();
 await expect(dashboard.locator('[data-tenant][aria-pressed=true]')).toContainText('Social Threader');
 await expect(dashboard.locator('[data-connection-node].selected')).toContainText('Production');
 await expect(textModel.getByText('★ Tenant default',{exact:true})).toBeVisible();
 await textModel.click();
 await dashboard.locator('summary').filter({hasText:'Tenant system prompt'}).click();
 await expect(tenantPrompt).toHaveValue('Keep answers concise.');
 await dashboard.locator('summary').filter({hasText:'Provider system prompt for Social Threader'}).click();
 await expect(providerPrompt).toHaveValue('Keep the provider draft.');

 await dashboard.getByRole('button',{name:'Tenant details and API access',exact:true}).click();
 await dashboard.getByRole('button',{name:'API access',exact:true}).click();
 await page.getByRole('dialog').getByRole('button',{name:'Create API key',exact:true}).click();
 dialog=page.getByRole('dialog',{name:'Save your tenant API key'});
 const secret=await dialog.getByLabel('Tenant API key').inputValue();
 const example=await dialog.locator('pre').textContent();
 const routed=await context.request.post(example.match(/curl '([^']+)'/)[1],{headers:{Authorization:`Bearer ${secret}`},data:JSON.parse(example.match(/-d '([^']+)'/)[1])});
 expect(routed.status(),await routed.text()).toBe(200);
 await dialog.getByRole('button',{name:'Close dialog',exact:true}).click();

 await production.getByRole('button',{name:'Production',exact:true}).click();
 await dashboard.getByRole('button',{name:'Detach from Social Threader',exact:true}).click();
 await page.getByRole('dialog').getByRole('button',{name:'Confirm',exact:true}).click();
 await expect(production).toContainText('Used by 1 tenant');
 await expect(production.getByRole('button',{name:'Connect',exact:true})).toBeVisible();

 const dictator=await startDictatorProtocolFixture();
 try {
  await createConnection(page,dashboard,{name:'Private speech server',provider:'dictator',fill:{'Dictator gRPC address':dictator.address,'Dictator gRPC bearer token':'browser-dictator-token'},select:{'Dictator gRPC TLS':'false'},secret:'browser-dictator-token'});
  await selectModelTask(dashboard,'transcription');
  await dashboard.locator('[data-model="whisper-base"]').click();
  const transcriptionSave=page.waitForResponse(defaultsSaved);
  await dashboard.getByRole('button',{name:'Use as default',exact:true}).click();
  expect((await (await transcriptionSave).json()).tenant.defaults).toMatchObject({transcription_provider:'dictator',transcription_model:'whisper-base'});
  await expect(dashboard).toHaveAttribute('aria-busy','false');
  await selectModelTask(dashboard,'speech_generation');
  await dashboard.locator('[data-model="qwen3-tts"]').click();
  const speechSave=page.waitForResponse(defaultsSaved);
  await dashboard.getByRole('button',{name:'Use as default',exact:true}).click();
  expect((await (await speechSave).json()).tenant.defaults).toMatchObject({speech_provider:'dictator',speech_model:'qwen3-tts',transcription_provider:'dictator',transcription_model:'whisper-base'});
  await expect(dashboard).toHaveAttribute('aria-busy','false');

  await dashboard.locator('[data-tenant]').filter({hasText:'Default'}).click();
  await expect(dashboard.locator('[data-tenant][aria-pressed=true]')).toContainText('Default');
  await createConnection(page,dashboard,{name:'Second speech server',provider:'speech-fixture',fill:{'Speech endpoint':dictator.address,'Speech bearer credential':'browser-dictator-token'},select:{'Dictator gRPC TLS':'false'},secret:'browser-dictator-token'});
  await createConnection(page,dashboard,{name:'Resource-only server',provider:'resource-fixture',fill:{'Speech endpoint':dictator.address,'Speech bearer credential':'browser-dictator-token'},select:{'Dictator gRPC TLS':'false'},secret:'browser-dictator-token'});
 } finally { await dictator.stop(); }
 await createConnection(page,dashboard,{name:'Media-only account',provider:'media-fixture',fill:{'Media account token':'browser-media-token'},secret:'browser-media-token'});
 await createConnection(page,dashboard,{name:'FAL images',provider:'fal',fill:{'FAL API key':'local-fal-key'},secret:'local-fal-key'});
 await createConnection(page,dashboard,{name:'ElevenLabs account',provider:'elevenlabs',fill:{'ElevenLabs API key':'local-eleven-key'},secret:'local-eleven-key'});
 await selectModelTask(dashboard,'speech_generation');
 await dashboard.locator('[data-model="eleven_flash_v2_5"]').click();
 const elevenSave=page.waitForResponse(defaultsSaved);
 await dashboard.getByRole('button',{name:'Use as default',exact:true}).click();
 expect((await (await elevenSave).json()).tenant.defaults).toMatchObject({speech_provider:'elevenlabs',speech_model:'eleven_flash_v2_5'});
 await expect(dashboard).toHaveAttribute('aria-busy','false');

 await page.reload();
 for(const name of ['Production','Second speech server','Resource-only server','Media-only account','FAL images','ElevenLabs account'])await expect(connection(name),name).toContainText('Connected');
 await expect(connection('Private speech server')).toBeVisible();
 await expect(dashboard.locator('[data-connection-node]')).toHaveCount(7);
 await connection('ElevenLabs account').getByRole('button',{name:'ElevenLabs account',exact:true}).click();
 await expect(dashboard.locator('[data-route]')).toContainText('ElevenLabs account');
 await selectModelTask(dashboard,'speech_generation');
 await expect(dashboard.locator('[data-model="eleven_flash_v2_5"]')).toHaveClass(/selected/);
 expect(errors).toEqual([]);
});

/**
 * Create a connection through the dashboard dialog, wait for the real provider verification, and confirm the secret stays hidden.
 * @param {import('@playwright/test').Page} page
 * @param {import('@playwright/test').Locator} dashboard
 * @param {{name:string, provider:string, fill:Record<string,string>, select?:Record<string,string>, secret:string}} connection
 */
async function createConnection(page,dashboard,{name,provider,fill,select={},secret}) {
 await dashboard.getByRole('button',{name:'Create connection',exact:true}).click();
 const dialog=page.getByRole('dialog');
 await dialog.getByLabel('Connection name').fill(name);
 await dialog.getByLabel('Provider',{exact:true}).selectOption(provider);
 for(const [label,value] of Object.entries(fill))await dialog.getByLabel(label,{exact:true}).fill(value);
 for(const [label,value] of Object.entries(select))await dialog.getByLabel(label,{exact:true}).selectOption(value);
 await dialog.getByRole('button',{name:'Create connection',exact:true}).click();
 await expect(dialog).not.toBeVisible();
 await expect(dashboard.locator('[data-connection-node]').filter({hasText:name})).toContainText('Connected');
 await expect(dashboard).not.toContainText(secret);
}

async function selectModelTask(root, task) {
 const target = root.locator(`[data-task="${task}"]`);
 await expect(target).toBeVisible();
 if (await target.getAttribute('aria-pressed') !== 'true') await target.click();
 const pressed = await root.locator('[data-task][aria-pressed="true"]').evaluateAll(elements=>elements.map(element=>element.getAttribute('data-task')));
 for (const id of pressed) {
  if (id && id !== task) await root.locator(`[data-task="${id}"]`).click();
 }
 await expect(target).toHaveAttribute('aria-pressed','true');
}
