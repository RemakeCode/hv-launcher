import deckyPlugin from '@decky/rollup';

const config = deckyPlugin();

config.output.sourcemap = process.env.NODE_ENV === 'development';

export default config;
