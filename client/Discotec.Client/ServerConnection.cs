using System.ComponentModel;
using System.IO;
using System.Net.WebSockets;
using System.Runtime.CompilerServices;
using System.Text.Json;
using System.Text.Json.Serialization;

namespace Discotec.Client;

/// <summary>
/// Connecting: tentativo in corso (Attempt = 1..MaxAttempts).
/// Connected: collegato.
/// Disconnected: tentativi esauriti, si riprova solo con Retry() (bottone ↻).
/// </summary>
public enum ConnectionState { Connecting, Connected, Disconnected }

/// <summary>Evento inviato dal server via WebSocket (vedi server/internal/ws/event.go).</summary>
public sealed record ServerEvent(
    [property: JsonPropertyName("seq")] ulong Seq,
    [property: JsonPropertyName("type")] string Type,
    [property: JsonPropertyName("ts")] DateTime Ts,
    [property: JsonPropertyName("data")] JsonElement Data);

/// <summary>
/// Tiene aperta la connessione WebSocket col server e la riapre da sola se cade.
/// Espone lo stato (per l'indicatore in UI) e gli eventi ricevuti.
/// </summary>
public sealed class ServerConnection : INotifyPropertyChanged, IDisposable
{
    private readonly AppConfig _config;
    private readonly SynchronizationContext? _ui;
    private readonly CancellationTokenSource _cts = new();
    private readonly SemaphoreSlim _retrySignal = new(0);
    private ulong _lastSeq;
    private ConnectionState _state = ConnectionState.Connecting;
    private int _attempt = 1;

    public const int MaxAttempts = 3;

    public ServerConnection(AppConfig config)
    {
        _config = config;
        _ui = SynchronizationContext.Current; // creato sul thread della UI
    }

    public ConnectionState State
    {
        get => _state;
        private set { if (_state != value) { _state = value; OnPropertyChanged(); } }
    }

    /// <summary>Numero del tentativo in corso (1..MaxAttempts).</summary>
    public int Attempt
    {
        get => _attempt;
        private set { if (_attempt != value) { _attempt = value; OnPropertyChanged(); } }
    }

    public event PropertyChangedEventHandler? PropertyChanged;
    public event EventHandler<ServerEvent>? EventReceived;

    public void Start() => _ = Task.Run(() => RunAsync(_cts.Token));

    /// <summary>Riparte con un nuovo giro di tentativi (bottone ↻).</summary>
    public void Retry()
    {
        if (State == ConnectionState.Disconnected && _retrySignal.CurrentCount == 0)
            _retrySignal.Release();
    }

    public void Dispose() => _cts.Cancel();

    private async Task RunAsync(CancellationToken ct)
    {
        var failures = 0;
        while (!ct.IsCancellationRequested)
        {
            if (failures >= MaxAttempts)
            {
                // Tentativi esauriti: si aspetta il bottone ↻
                OnUi(() => State = ConnectionState.Disconnected);
                try { await _retrySignal.WaitAsync(ct); } catch (OperationCanceledException) { return; }
                failures = 0;
            }

            var attempt = failures + 1;
            OnUi(() => { Attempt = attempt; State = ConnectionState.Connecting; });

            var connected = false;
            try
            {
                using var ws = new ClientWebSocket();
                // Ping periodico: se il server sparisce senza chiudere, ce ne accorgiamo in ~20 s.
                ws.Options.KeepAliveInterval = TimeSpan.FromSeconds(10);
                ws.Options.KeepAliveTimeout = TimeSpan.FromSeconds(10);

                // Massimo 5 s per tentativo (un IP che non risponde altrimenti blocca per ~20 s).
                using (var connectCts = CancellationTokenSource.CreateLinkedTokenSource(ct))
                {
                    connectCts.CancelAfter(TimeSpan.FromSeconds(5));
                    await ws.ConnectAsync(_config.WebSocketUri(_lastSeq), connectCts.Token);
                }

                connected = true;
                failures = 0;
                OnUi(() => State = ConnectionState.Connected);
                await ReceiveLoopAsync(ws, ct);
            }
            catch (OperationCanceledException) when (ct.IsCancellationRequested)
            {
                return;
            }
            catch (Exception ex)
            {
                System.Diagnostics.Debug.WriteLine($"[ws] {ex.Message}");
            }

            // Caduta dopo essere stati connessi: nuovo giro di tentativi da 1.
            // Tentativo fallito: conta come fallimento.
            if (!connected) failures++;

            if (failures < MaxAttempts)
            {
                try { await Task.Delay(TimeSpan.FromSeconds(2), ct); } catch (OperationCanceledException) { return; }
            }
        }
    }

    private async Task ReceiveLoopAsync(ClientWebSocket ws, CancellationToken ct)
    {
        var buffer = new byte[8192];
        using var message = new MemoryStream();
        while (ws.State == WebSocketState.Open)
        {
            var result = await ws.ReceiveAsync(buffer, ct);
            if (result.MessageType == WebSocketMessageType.Close)
                return;

            message.Write(buffer, 0, result.Count);
            if (!result.EndOfMessage)
                continue;

            var ev = JsonSerializer.Deserialize<ServerEvent>(message.ToArray());
            message.SetLength(0);
            if (ev is null) continue;

            _lastSeq = ev.Seq; // alla riconnessione chiediamo gli eventi persi (since)
            OnUi(() => EventReceived?.Invoke(this, ev));
        }
    }

    private void OnUi(Action action)
    {
        if (_ui is null) action();
        else _ui.Post(_ => action(), null);
    }

    private void OnPropertyChanged([CallerMemberName] string? name = null)
        => PropertyChanged?.Invoke(this, new PropertyChangedEventArgs(name));
}
