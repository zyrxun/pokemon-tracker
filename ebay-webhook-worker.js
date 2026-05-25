// eBay Marketplace Account Deletion webhook
// Set two environment variables in Val.town (or Cloudflare Workers) Settings → Variables:
//   EBAY_VERIFICATION_TOKEN = xK9mP2qL8vN4jR7wB3cF6hT1nQ5sY0eA
//   EBAY_ENDPOINT_URL       = https://yourname-valname.web.val.run  (exact URL from eBay dashboard, no trailing slash)

export default async function(req) {
  const url = new URL(req.url);
  const token = Deno.env.get("EBAY_VERIFICATION_TOKEN") ?? "";
  const endpointURL = (Deno.env.get("EBAY_ENDPOINT_URL") ?? "").replace(/\/$/, "");

  if (req.method === "GET") {
    const code = url.searchParams.get("challenge_code");
    if (!code) return new Response("eBay webhook active");

    const data = new TextEncoder().encode(code + token + endpointURL);
    const hashBuf = await crypto.subtle.digest("SHA-256", data);
    const hex = Array.from(new Uint8Array(hashBuf))
      .map(b => b.toString(16).padStart(2, "0")).join("");

    return new Response(JSON.stringify({ challengeResponse: hex }), {
      headers: { "Content-Type": "application/json" },
    });
  }

  if (req.method === "POST") return new Response("OK");
  return new Response("Method Not Allowed", { status: 405 });
}
