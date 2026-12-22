namespace TallyBridge;

// Registro de la app: %LOCALAPPDATA%\TallyBridge\prueba-windows.txt. Sirve para revisar qué pasó sin mirar la
// pantalla (en las pruebas, por SSH). En el paquete de la Store, Windows lo guarda en la carpeta propia de la app. Nunca se anota la clave de la API.
public static class Prueba
{
    private static readonly object Cerrojo = new();
    public static readonly string Archivo = Path.Combine(
        Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData), "TallyBridge", "prueba-windows.txt");

    /// Al pasar de este tamaño se empieza de nuevo; lo anterior queda en «.anterior», así el registro nunca crece sin fin.
    private const long Maximo = 1 << 20;

    public static void Anotar(string texto)
    {
        try
        {
            lock (Cerrojo)
            {
                Directory.CreateDirectory(Path.GetDirectoryName(Archivo)!);
                if (new FileInfo(Archivo) is { Exists: true, Length: > Maximo }) File.Move(Archivo, Archivo + ".anterior", true);
                File.AppendAllText(Archivo, $"{DateTime.Now:HH:mm:ss.fff}  {texto}{Environment.NewLine}");
            }
        }
        catch
        {
            // sin registro no se pierde nada de la app
        }
    }
}
