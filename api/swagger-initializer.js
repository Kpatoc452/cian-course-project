window.onload = () => {
  window.ui = SwaggerUIBundle({
    url: "/openapi.yaml",
    dom_id: "#swagger-ui",
    validatorUrl: null,
    deepLinking: true,
    filter: true,
    docExpansion: "list",
    displayRequestDuration: true,
    defaultModelsExpandDepth: -1,
  });
};
