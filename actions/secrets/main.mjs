// The action's entry point (action.yml's runs.main). index.mjs is the
// library, which the tests import without running it.

import { escapeData, main } from "./index.mjs";

main().catch((err) => {
  process.stdout.write(`::error::${escapeData(err.message)}\n`);
  process.exitCode = 1;
});
