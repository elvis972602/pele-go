// Runs pele.wasm outside the main thread. The first message is the compiled
// module, and every other message is the source of a diagram. An exception means
// that the Go program can no longer be used, and is reported by the error event
// of the worker.
"use strict";

importScripts("wasm_exec.js");

onmessage = async ({ data }) => {
  if (data instanceof WebAssembly.Module) {
    const go = new Go();
    go.run(await WebAssembly.instantiate(data, go.importObject));
    postMessage("ready");
    return;
  }
  const start = performance.now();
  let result;
  try {
    result = peleRender(data);
  } catch (error) {
    result = { fatal: String(error) };
  }
  // The function returns nothing if the program exits.
  result ??= { fatal: "The program exited." };
  result.time = performance.now() - start;
  postMessage(result);
};
