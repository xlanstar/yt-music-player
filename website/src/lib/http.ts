export const plainTextType = "text/plain; charset=utf-8";

export function textResponse(body: string, type = plainTextType): Response {
  return new Response(body, { headers: { "Content-Type": type } });
}
