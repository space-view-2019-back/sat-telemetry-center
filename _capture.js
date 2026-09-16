async page => {
  let capturedBody = null;
  await page.context().route('**/api/v1/judge/rules', async route => {
    if(route.request().method() === 'POST') {
      capturedBody = route.request().postData();
      await route.fulfill({status:200, contentType:'application/json', body: JSON.stringify({code:0, message:'ok', data:{id:'mock_id', revisionId:'mock_rev', ruleCode:'mock'}})});
    } else {
      await route.continue();
    }
  });
  globalThis.__captured = () => capturedBody;
}