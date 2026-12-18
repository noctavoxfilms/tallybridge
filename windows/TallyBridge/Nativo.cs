using System.Runtime.CompilerServices;
using System.Runtime.InteropServices;

namespace TallyBridge;

// Las llamadas a Windows que WinUI no tiene: el ícono de la bandeja, los mensajes que llegan a la ventana y
// dónde está cada pantalla. Con LibraryImport (el código de cada llamada se arma al compilar: sirve con
// Native AOT, sin nada en tiempo de ejecución).
internal static unsafe partial class Nativo
{
    public const uint WM_APP = 0x8000;
    public const uint WM_ENDSESSION = 0x0016;
    public const uint WM_CONTEXTMENU = 0x007B;
    public const uint NIN_SELECT = 0x0400;
    public const uint NIN_KEYSELECT = 0x0401;

    public const uint NIM_ADD = 0, NIM_MODIFY = 1, NIM_DELETE = 2, NIM_SETVERSION = 4;
    public const uint NIF_MESSAGE = 0x01, NIF_ICON = 0x02, NIF_TIP = 0x04, NIF_INFO = 0x10, NIF_SHOWTIP = 0x80;
    public const uint NOTIFYICON_VERSION_4 = 4;
    public const uint NIIF_NONE = 0, NIIF_RESPECT_QUIET_TIME = 0x80;

    [StructLayout(LayoutKind.Sequential)]
    public struct NOTIFYICONDATAW
    {
        public uint cbSize;
        public nint hWnd;
        public uint uID;
        public uint uFlags;
        public uint uCallbackMessage;
        public nint hIcon;
        public fixed char szTip[128];
        public uint dwState;
        public uint dwStateMask;
        public fixed char szInfo[256];
        public uint uVersion;
        public fixed char szInfoTitle[64];
        public uint dwInfoFlags;
        public Guid guidItem;
        public nint hBalloonIcon;
    }

    [StructLayout(LayoutKind.Sequential)]
    public struct NOTIFYICONIDENTIFIER
    {
        public uint cbSize;
        public nint hWnd;
        public uint uID;
        public Guid guidItem;
    }

    [StructLayout(LayoutKind.Sequential)]
    public struct RECT
    {
        public int Left, Top, Right, Bottom;
    }

    [StructLayout(LayoutKind.Sequential)]
    public struct POINT
    {
        public int X, Y;
    }

    /// Copia un texto a un campo de largo fijo de NOTIFYICONDATAW (se corta si no entra).
    public static void Copiar(char* destino, int largo, string texto)
    {
        var n = Math.Min(texto.Length, largo - 1);
        for (var i = 0; i < n; i++) destino[i] = texto[i];
        destino[n] = '\0';
    }

    [LibraryImport("shell32.dll", EntryPoint = "Shell_NotifyIconW")]
    [return: MarshalAs(UnmanagedType.Bool)]
    public static partial bool Shell_NotifyIcon(uint mensaje, NOTIFYICONDATAW* datos);

    [LibraryImport("shell32.dll")]
    public static partial int Shell_NotifyIconGetRect(NOTIFYICONIDENTIFIER* icono, RECT* lugar);

    [LibraryImport("user32.dll", EntryPoint = "LoadImageW", StringMarshalling = StringMarshalling.Utf16)]
    public static partial nint LoadImage(nint instancia, string nombre, uint tipo, int ancho, int alto, uint opciones);

    public const uint IMAGE_ICON = 1, LR_LOADFROMFILE = 0x10;

    [LibraryImport("user32.dll")]
    [return: MarshalAs(UnmanagedType.Bool)]
    public static partial bool DestroyIcon(nint icono);

    [LibraryImport("user32.dll", EntryPoint = "RegisterWindowMessageW", StringMarshalling = StringMarshalling.Utf16)]
    public static partial uint RegisterWindowMessage(string nombre);

    [LibraryImport("user32.dll", EntryPoint = "PostMessageW")]
    [return: MarshalAs(UnmanagedType.Bool)]
    public static partial bool PostMessage(nint ventana, uint mensaje, nint wParam, nint lParam);

    public const nint HWND_BROADCAST = 0xFFFF;

    [LibraryImport("user32.dll")]
    [return: MarshalAs(UnmanagedType.Bool)]
    public static partial bool AllowSetForegroundWindow(uint proceso);

    public const uint ASFW_ANY = 0xFFFFFFFF;

    [LibraryImport("user32.dll")]
    [return: MarshalAs(UnmanagedType.Bool)]
    public static partial bool SetForegroundWindow(nint ventana);

    [LibraryImport("user32.dll")]
    [return: MarshalAs(UnmanagedType.Bool)]
    public static partial bool GetCursorPos(POINT* punto);

    [LibraryImport("user32.dll")]
    public static partial nint GetForegroundWindow();

    /// Orden en que Windows cierra los procesos al apagar o cerrar la sesión: más alto, antes (por omisión 0x280).
    [LibraryImport("kernel32.dll")]
    [return: MarshalAs(UnmanagedType.Bool)]
    public static partial bool SetProcessShutdownParameters(uint nivel, uint opciones);

    [LibraryImport("user32.dll", EntryPoint = "GetClassNameW")]
    public static partial int GetClassName(nint ventana, char* nombre, int largo);

    /// La clase de la ventana que está al frente (para el registro de prueba).
    public static string ClaseAlFrente()
    {
        var h = GetForegroundWindow();
        var b = stackalloc char[128];
        var n = GetClassName(h, b, 128);
        return $"{h} {new string(b, 0, Math.Max(0, n))}";
    }

    [LibraryImport("user32.dll")]
    public static partial uint GetDpiForWindow(nint ventana);

    [LibraryImport("user32.dll")]
    public static partial int GetSystemMetricsForDpi(int que, uint dpi);

    public const int SM_CXSMICON = 49;

    [LibraryImport("user32.dll")]
    public static partial nint MonitorFromPoint(POINT punto, uint opciones);

    public const uint MONITOR_DEFAULTTONEAREST = 2;

    [LibraryImport("shcore.dll")]
    public static partial int GetDpiForMonitor(nint monitor, int tipo, uint* dpiX, uint* dpiY);

    [LibraryImport("dwmapi.dll")]
    public static partial int DwmSetWindowAttribute(nint ventana, uint atributo, void* valor, uint largo);

    public const uint DWMWA_WINDOW_CORNER_PREFERENCE = 33;
    public const int DWMWCP_ROUND = 2;

    // Para escuchar los mensajes que Windows le manda a la ventana (los del ícono y los nuestros).
    [LibraryImport("comctl32.dll")]
    [return: MarshalAs(UnmanagedType.Bool)]
    public static partial bool SetWindowSubclass(nint ventana,
        delegate* unmanaged[Stdcall]<nint, uint, nint, nint, nuint, nuint, nint> proc, nuint id, nuint datos);

    [LibraryImport("comctl32.dll")]
    [return: MarshalAs(UnmanagedType.Bool)]
    public static partial bool RemoveWindowSubclass(nint ventana,
        delegate* unmanaged[Stdcall]<nint, uint, nint, nint, nuint, nuint, nint> proc, nuint id);

    [LibraryImport("comctl32.dll")]
    public static partial nint DefSubclassProc(nint ventana, uint mensaje, nint wParam, nint lParam);

    /// Los ppp de la pantalla donde está un punto (la bandeja puede estar en otra que la ventana).
    public static uint DpiEn(int x, int y)
    {
        var m = MonitorFromPoint(new POINT { X = x, Y = y }, MONITOR_DEFAULTTONEAREST);
        uint dx = 96, dy = 96;
        return m != 0 && GetDpiForMonitor(m, 0, &dx, &dy) == 0 ? dx : 96;
    }

    public static ushort Bajo(nint v) => (ushort)((ulong)v & 0xFFFF);
    public static short X(nint v) => (short)((ulong)v & 0xFFFF);
    public static short Y(nint v) => (short)(((ulong)v >> 16) & 0xFFFF);
}
