var builder = WebApplication.CreateBuilder(args);
var app = builder.Build();
var port = int.Parse(Environment.GetEnvironmentVariable("ASPNETCORE_HTTP_PORTS"));

app.MapGet("/ping", () => new {port = port, status = "ok"});
app.Run();
