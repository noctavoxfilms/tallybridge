namespace TallyBridge;

// Registro de la prueba de Windows: %LOCALAPPDATA%\TallyBridge\prueba-windows.txt. Sirve para revisar
// por SSH qué pasó sin mirar la pantalla. Nunca se anota la clave de la API.
public static class Prueba
{
    private static readonly object Cerrojo = new();
    public static readonly string Archivo = Path.Combine(
        Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData), "TallyBridge", "prueba-windows.txt");

    public static void Anotar(string texto)
    {
        try
        {
            lock (Cerrojo)
            {
                Directory.CreateDirectory(Path.GetDirectoryName(Archivo)!);
                File.AppendAllText(Archivo, $"{DateTime.Now:HH:mm:ss.fff}  {texto}{Environment.NewLine}");
            }
        }
        catch
        {
            // sin registro no se pierde nada de la app
        }
    }
}
