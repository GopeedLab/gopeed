const path = require('path');
const upstream = process.env.GOPEED_YOUTUBE_SOURCE;
if (!upstream) throw new Error('Set GOPEED_YOUTUBE_SOURCE to the checksum-pinned extension checkout');
const modules = path.join(upstream, 'node_modules');
module.exports = {
  mode: 'production',
  target: 'web',
  entry: path.join(__dirname, 'player_ast_entry.js'),
  output: { filename: 'ast.js', path: path.join(__dirname, 'testdata/player') },
  devtool: false,
  resolve: {
    alias: { '@yt-ast': path.join(modules, 'youtubei.js/dist/src/utils/javascript') },
    modules: [modules],
  },
  module: {
    rules: [{
      test: /\.m?js$/,
      use: {
        loader: path.join(modules, 'babel-loader'),
        options: {
          configFile: false, babelrc: false,
          presets: [[path.join(modules, '@babel/preset-env'), {
            exclude: ['transform-async-to-generator', 'transform-regenerator'],
          }]],
        },
      },
    }],
  },
};
