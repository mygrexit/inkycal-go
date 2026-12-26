// The builder's own server. Its token is part of the address the builder printed.

export const token = new URLSearchParams(location.hash.slice(1)).get("token") || "";

// api sends a request and returns the response; a refusal is thrown with the server's words.
// A File or Blob goes out as it is, anything else as JSON.
export async function api(method, path, body) {
  const headers = { "X-Inkycal-Token": token };
  if (!(body instanceof Blob)) headers["Content-Type"] = "application/json";
  const res = await fetch(path, { method, headers, body: body === undefined || body instanceof Blob ? body : JSON.stringify(body) });
  if (!res.ok) throw new Error((await res.text()).trim() || res.statusText);
  return res;
}
