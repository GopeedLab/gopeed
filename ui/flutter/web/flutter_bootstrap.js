{{flutter_js}}
{{flutter_build_config}}

// The Web server serves each build under a URL derived from its contents.
const assets = new URL('.', document.currentScript.src);
_flutter.loader.load({
  config: {
    entrypointBaseUrl: assets.href,
    assetBase: assets.href,
    canvasKitBaseUrl: new URL('canvaskit/', assets).href,
  },
  serviceWorkerSettings: {
    serviceWorkerVersion: {{flutter_service_worker_version}},
  },
});
