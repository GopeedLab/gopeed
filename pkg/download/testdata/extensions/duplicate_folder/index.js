gopeed.events.onResolve(function (ctx) {
  var scenarios = {
    '/share': {
      resourceName: '冰环',
      files: [{ name: '冰环X_1.7.0.apk', path: '冰环' }],
    },
    '/share/nested': {
      resourceName: '冰环',
      files: [{ name: 'readme.txt', path: '冰环/docs' }],
    },
    '/share/similar': {
      resourceName: '冰环',
      files: [{ name: 'similar.txt', path: '冰环-extra' }],
    },
    '/share/backslash': {
      resourceName: '冰环',
      files: [{ name: 'readme.txt', path: '冰环\\docs' }],
    },
    '/share/deep': {
      resourceName: '冰环',
      files: [{ name: 'readme.txt', path: '冰环/冰环/docs' }],
    },
    '/share/slashes': {
      resourceName: '冰环',
      files: [{ name: 'readme.txt', path: '/冰环/docs/' }],
    },
    '/share/mixed': {
      resourceName: '冰环',
      files: [
        { name: '冰环X_1.7.0.apk', path: '冰环' },
        { name: 'extra.txt', path: '冰环-extra' },
      ],
    },
    '/share/sanitized': {
      resourceName: '冰环:分享',
      files: [{ name: 'readme.txt', path: '冰环_分享/docs' }],
    },
  }
  var scenario = scenarios[ctx.req.url.replace('https://example.com', '')]
  if (!scenario) {
    return
  }
  ctx.res = {
    name: scenario.resourceName,
    files: scenario.files.map(function (file) {
      return {
        name: file.name,
        path: file.path,
        size: 1024,
        req: {
          url: ctx.req.url.replace('/share', '/files'),
        },
      }
    }),
  }
})
