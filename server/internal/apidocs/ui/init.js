// Starts Swagger UI on the description served next to it (ADR 0018). A file
// of its own, not an inline script, so that the Content-Security-Policy of
// the page can forbid inline scripts.
window.ui = SwaggerUIBundle({
  url: "../openapi.yaml",
  dom_id: "#swagger-ui",
  deepLinking: true,
});
