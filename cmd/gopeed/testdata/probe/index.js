gopeed.events.onResolve(async ctx => {
  gopeed.logger.info("probe started")
  const target = ctx.req.labels?.target
  const name = target ? await (await fetch(target)).text() : gopeed.host.env.version
  const webview = await gopeed.runtime.webview.isAvailable()
  ctx.res = { name, files: [{ name: "webview-" + webview, req: { url: ctx.req.url } }] }
})
