// The Cloudflare Worker for https://www.dhruvagarwal.in/sarvam/ineuro/.
// All the logic is in routing.js; this file only hands it Cloudflare's own fetch.
import { handle } from "./routing.js";

export default {
  fetch(request, env) {
    return handle(request, env, { fetch: (input, init) => fetch(input, init) });
  },
};
