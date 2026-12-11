using System.IO;
using System.Text.Json;
using System.Text.Json.Serialization;

namespace Discotec.Client;

/// <summary>
/// Configurazione della postazione, letta da config.json accanto all'eseguibile.
/// </summary>
public sealed record AppConfig
{
    public const string FileName = "config.json";

    [JsonPropertyName("station")]
    public string Station { get; init; } = "";

    [JsonPropertyName("server_url")]
    public string ServerUrl { get; init; } = "";

    [JsonPropertyName("ws_token")]
    public string WsToken { get; init; } = "";

    /// <summary>URL del WebSocket, es. ws://192.168.1.10:8080/ws?token=...</summary>
    public Uri WebSocketUri(ulong since = 0)
    {
        var b = new UriBuilder(ServerUrl.TrimEnd('/') + "/ws");
        b.Scheme = b.Scheme == Uri.UriSchemeHttps ? "wss" : "ws";
        b.Query = "token=" + Uri.EscapeDataString(WsToken) + (since > 0 ? "&since=" + since : "");
        return b.Uri;
    }

    /// <summary>
    /// Legge e controlla config.json. Se manca o non è valido lancia
    /// ConfigException con un messaggio da mostrare all'operatore.
    /// </summary>
    public static AppConfig Load()
    {
        var path = Path.Combine(AppContext.BaseDirectory, FileName);
        if (!File.Exists(path))
            throw new ConfigException($"File di configurazione non trovato:\n{path}");

        AppConfig? cfg;
        try
        {
            cfg = JsonSerializer.Deserialize<AppConfig>(File.ReadAllText(path));
        }
        catch (JsonException ex)
        {
            throw new ConfigException($"Il file {FileName} non è un JSON valido:\n{ex.Message}");
        }

        if (cfg is null)
            throw new ConfigException($"Il file {FileName} è vuoto.");
        if (string.IsNullOrWhiteSpace(cfg.Station))
            throw new ConfigException("Manca il campo \"station\" (nome della postazione).");
        if (!Uri.TryCreate(cfg.ServerUrl, UriKind.Absolute, out var url) ||
            (url.Scheme != Uri.UriSchemeHttp && url.Scheme != Uri.UriSchemeHttps))
            throw new ConfigException("Il campo \"server_url\" deve essere un indirizzo tipo http://192.168.1.10:8080");
        if (string.IsNullOrWhiteSpace(cfg.WsToken))
            throw new ConfigException("Manca il campo \"ws_token\" (deve essere uguale a WS_TOKEN nel .env del server).");

        return cfg;
    }
}

public sealed class ConfigException(string message) : Exception(message);
