using System.Windows;

namespace Discotec.Client;

public partial class App : Application
{
    private void OnStartup(object sender, StartupEventArgs e)
    {
        AppConfig config;
        try
        {
            config = AppConfig.Load();
        }
        catch (ConfigException ex)
        {
            MessageBox.Show(
                ex.Message + "\n\nContatta chi gestisce il sistema.",
                "Discotec - configurazione non valida",
                MessageBoxButton.OK, MessageBoxImage.Error);
            Shutdown(1);
            return;
        }

        var window = new MainWindow(config);
        MainWindow = window;
        window.Show();
    }
}
