using System.Windows;
using System.Windows.Controls;

namespace Discotec.Client;

public partial class MainWindow : Window
{
    public string Station { get; }
    public ServerConnection Connection { get; }

    public MainWindow(AppConfig config)
    {
        InitializeComponent();

        Station = config.Station;
        Connection = new ServerConnection(config);
        DataContext = this; // lo XAML legge Station e Connection.State da qui

        Connection.EventReceived += (_, ev) =>
            System.Diagnostics.Debug.WriteLine($"[ws] evento {ev.Seq} {ev.Type}");
        Connection.Start();
    }

    private void OnHomeButtonClick(object sender, RoutedEventArgs e)
    {
        var screen = (string)((Button)sender).Tag;
        MessageBox.Show($"La schermata \"{screen}\" non è ancora pronta.", "Discotec");
    }

    private void OnRetryClick(object sender, RoutedEventArgs e) => Connection.Retry();

    protected override void OnClosed(EventArgs e)
    {
        Connection.Dispose();
        base.OnClosed(e);
    }
}
