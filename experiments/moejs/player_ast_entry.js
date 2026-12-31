// The actual extraction pipeline from youtubei.js 18.0.0 Player.create.
// Third-party implementations are imported, never substituted with stubs.
import { JsAnalyzer } from '@yt-ast/JsAnalyzer.js';
import { JsExtractor } from '@yt-ast/JsExtractor.js';
import { nsigMatcher, timestampMatcher } from '@yt-ast/matchers.js';
import structuredClonePolyfill from '@ungap/structured-clone';

// Match the extension's src/polyfills.js policy; WebView uses its native API.
const cloneImplementation = typeof globalThis.structuredClone === 'function' ? 'native' : 'extension_polyfill';
if (cloneImplementation === 'extension_polyfill') globalThis.structuredClone = structuredClonePolyfill;

globalThis.playerASTExtract = function (source) {
  const started = Date.now();
  let parseFinished = 0;
  let analysisFinished = 0;
  class TimedAnalyzer extends JsAnalyzer {
    analyzeAst() {
      parseFinished = Date.now();
      super.analyzeAst();
      analysisFinished = Date.now();
    }
  }
  const analyzer = new TimedAnalyzer(source, {
    extractions: [
      { friendlyName: 'nsigFunction', match: nsigMatcher },
      { friendlyName: 'signatureTimestampVar', match: timestampMatcher, collectDependencies: false },
    ],
  });
  const data = new JsExtractor(analyzer).buildScript({
    disallowSideEffectInitializers: true,
    exportRawValues: true,
    rawValueOnly: ['signatureTimestampVar'],
  });
  const finished = Date.now();
  return JSON.stringify({
    clone_implementation: cloneImplementation,
    parse_seconds: (parseFinished - started) / 1000,
    analyze_seconds: (analysisFinished - parseFinished) / 1000,
    extract_seconds: (finished - analysisFinished) / 1000,
    total_seconds: (finished - started) / 1000,
    result: {
      signature_timestamp: Number(data.exportedRawValues?.signatureTimestampVar) || 0,
      exported: data.exported,
      output: data.output,
    },
  });
};
