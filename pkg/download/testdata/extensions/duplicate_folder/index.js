gopeed.events.onResolve(function (ctx) {
  var filePath = '冰环'
  var fileName = '冰环X_1.7.0.apk'
  if (ctx.req.url.indexOf('/share/nested') >= 0) {
    filePath = '冰环/docs'
    fileName = 'readme.txt'
  } else if (ctx.req.url.indexOf('/share/similar') >= 0) {
    filePath = '冰环-extra'
    fileName = 'similar.txt'
  }
  ctx.res = {
    name: '冰环',
    files: [
      {
        name: fileName,
        path: filePath,
        size: 1024,
        req: {
          url: ctx.req.url.replace('/share', '/files'),
        },
      },
    ],
  }
})
