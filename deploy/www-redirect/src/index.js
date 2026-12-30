// Sends every request for a name without "www" (and for the .com domain) to the same path on
// https://www.dhruvagarwal.in, so the site has one address.
const TARGET = "https://www.dhruvagarwal.in";

export default {
  fetch(request) {
    const url = new URL(request.url);
    return new Response(null, { status: 301, headers: { Location: TARGET + url.pathname + url.search } });
  },
};
