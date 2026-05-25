"use server";

import { revalidatePath } from "next/cache";
import { toProductId } from "@/lib/utils";

const API_URL = process.env.API_URL ?? "http://localhost:8080";
const API_TOKEN = process.env.API_TOKEN ?? "";

const authHeaders = {
  Authorization: `Bearer ${API_TOKEN}`,
  "Content-Type": "application/json",
};

export async function addPortfolioCard(data: {
  card_name: string;
  quantity: number;
  purchase_price_nzd: number;
  condition: string;
}) {
  const card_id = toProductId(data.card_name);
  const res = await fetch(`${API_URL}/api/v1/portfolio`, {
    method: "POST",
    headers: authHeaders,
    body: JSON.stringify({ ...data, card_id }),
  });
  if (!res.ok) {
    const text = await res.text();
    throw new Error(text);
  }
  revalidatePath("/portfolio");
}

export async function updatePortfolioCard(id: number, quantity: number, condition: string) {
  const res = await fetch(`${API_URL}/api/v1/portfolio/${id}`, {
    method: "PUT",
    headers: authHeaders,
    body: JSON.stringify({ quantity, condition }),
  });
  if (!res.ok) {
    const text = await res.text();
    throw new Error(text);
  }
  revalidatePath("/portfolio");
}

export async function addToWatchlist(productName: string) {
  const productId = toProductId(productName);
  const res = await fetch(`${API_URL}/api/v1/watchlist`, {
    method: "POST",
    headers: authHeaders,
    body: JSON.stringify({ product_id: productId, product_name: productName, price_alert_nzd: 0 }),
  });
  if (!res.ok) throw new Error(await res.text());
  revalidatePath("/");
}

export async function removeFromWatchlist(productId: string) {
  const res = await fetch(`${API_URL}/api/v1/watchlist/${encodeURIComponent(productId)}`, {
    method: "DELETE",
    headers: authHeaders,
  });
  if (!res.ok) throw new Error(await res.text());
  revalidatePath("/");
}

export async function deletePortfolioCard(id: number) {
  const res = await fetch(`${API_URL}/api/v1/portfolio/${id}`, {
    method: "DELETE",
    headers: authHeaders,
  });
  if (!res.ok) {
    const text = await res.text();
    throw new Error(text);
  }
  revalidatePath("/portfolio");
}
