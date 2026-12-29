// Where the browser reaches the API.
// - NEXT_PUBLIC_API_URL, when set at build time, always wins (a deployed site sets it).
// - Otherwise it follows the address the page was opened at, so the same running site works on
//   this computer (localhost) and on a phone on the Wi-Fi (http://192.168.x.x:3000): the API is
//   the same machine on port 8080. Over https both come through one address, so the path alone is enough.
export function apiBase(): string {
  if (process.env.NEXT_PUBLIC_API_URL) return process.env.NEXT_PUBLIC_API_URL;
  if (typeof location === "undefined") return "http://localhost:8080";
  return location.protocol === "https:" ? "" : `http://${location.hostname}:8080`;
}
