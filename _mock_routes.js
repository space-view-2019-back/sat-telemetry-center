async page => {
  await page.context().route('**/api/v1/judge/rules', async route => {
    const url = route.request().url();
    if (url.match(/\/rules\/\d+/)) {
      await route.fulfill({status:200, contentType:'application/json', body: JSON.stringify({code:0, message:'success', data:{rule:{id:'42',ruleCode:'RULE_TEST_001',ruleName:'测试规则',status:'PUBLISHED',priority:0,missingDataPolicy:'ON_ACCESS',paramCount:3,readableExpression:'测试表达式',satelliteCode:'SAT_001',createdAt:'2026-08-01T00:00:00Z',updatedAt:'2026-08-12T00:00:00Z'},draftRuleTree:{id:'root',type:'GROUP',group:{connector:'ALL',children:[]}},publishedRuleTree:{id:'root',type:'GROUP',group:{connector:'ALL',children:[]}}}})});
    } else {
      await route.fulfill({status:200, contentType:'application/json', body: JSON.stringify({code:0, message:'success', data:{list:[{id:'42',ruleCode:'RULE_TEST_001',ruleName:'测试规则',status:'PUBLISHED',priority:0,missingDataPolicy:'ON_ACCESS',paramCount:3,readableExpression:'测试表达式',satelliteCode:'SAT_001',createdAt:'2026-08-01T00:00:00Z',updatedAt:'2026-08-12T00:00:00Z'}],total:1,page:1,pageSize:10,stats:{total:1,published:1,draft:0,disabled:0,parameterCodes:3}}})});
    }
  });
  await page.context().route('**/api/v1/judge/rule-params**', async route => {
    await route.fulfill({status:200, contentType:'application/json', body: JSON.stringify({code:0, message:'success', data:{list:['TEMP_001','VOLTAGE','CURRENT']}})});
  });
  await page.context().route('**/api/v1/platform/satellites**', async route => {
    await route.fulfill({status:200, contentType:'application/json', body: JSON.stringify({code:0, message:'success', data:{list:[{id:'1',satelliteName:'卫星一号',satelliteCode:'SAT_001',source:1,packageCount:0,paramCount:0,createAt:'2026-08-01',updateAt:'2026-08-12'},{id:'2',satelliteName:'卫星二号',satelliteCode:'SAT_002',source:1,packageCount:0,paramCount:0,createAt:'2026-08-01',updateAt:'2026-08-12'}],total:2,page:1,pageSize:500}})});
  });
};