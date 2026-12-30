// TermixRdpHost — hosts the Windows Remote Desktop ActiveX control for
// Termix Explorer. Unlike mstsc it can be given the password directly
// (ClearTextPassword), which also works with Credential Guard, where saved
// Windows credentials are refused.
//
// Usage: TermixRdpHost.exe server=<host> [port=3389] [user=] [domain=]
//        [width=] [height=] [scale=100] [title=] [window=1] [selftest=1]
// The password is read from the first line of stdin (never the command line).
//
// TermixRdpHost.exe verify=check|1 [message=] [hwnd=] — Windows Hello for the app
// lock: prints the availability resp. the verification result.
// Exit code 0 = normal disconnect; a failure reason is written to stderr.

using System;
using System.Collections.Generic;
using System.Drawing;
using System.Reflection;
using System.Runtime.InteropServices;
using System.Windows.Forms;
using Windows.Foundation;
using Windows.Security.Credentials.UI;

class RdpAx : AxHost
{
    public RdpAx(string clsid) : base(clsid) { }
    public object Ocx { get { return GetOcx(); } }
}

static class Program
{
    // Newest first: MsTscAx.MsTscAx.13 … .9 (Windows 10/11).
    static readonly string[] Clsids = {
        "3F859AA3-C2D4-4FAA-B0E4-FD0C9C4E5E3A", "1DF7C823-B2D4-4B54-975A-F2AC5D7CF8B8",
        "A0C63C30-F08D-4AB4-907C-34905D770C7D", "8B918B82-7985-4C24-89DF-C33AD2BBFBCD",
        "A3BC03A0-041D-42E3-AD22-882B7865C9C5",
    };

    [DllImport("user32.dll")] static extern bool SetProcessDpiAwarenessContext(IntPtr value);
    [DllImport("user32.dll")] static extern IntPtr GetParent(IntPtr hWnd);
    [DllImport("user32.dll")] static extern bool IsWindow(IntPtr hWnd);

    static object Get(object o, string n) { return o.GetType().InvokeMember(n, BindingFlags.GetProperty, null, o, null); }
    static void Set(object o, string n, object v) { o.GetType().InvokeMember(n, BindingFlags.SetProperty, null, o, new object[] { v }); }
    static object Call(object o, string n, params object[] a) { return o.GetType().InvokeMember(n, BindingFlags.InvokeMethod, null, o, a); }
    static bool TrySet(object o, string n, object v) { try { Set(o, n, v); return true; } catch { return false; } }

    static string LogPath = System.IO.Path.Combine(
        Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData), "Raxoon", "rdphost.log");

    static void Log(string msg)
    {
        try { System.IO.File.AppendAllText(LogPath, DateTime.Now.ToString("s") + " " + msg + Environment.NewLine); } catch { }
    }

    static string Describe(Exception ex)
    {
        var inner = ex.InnerException ?? ex;
        return "0x" + Marshal.GetHRForException(inner).ToString("X8") + " " + inner.Message;
    }

    // New remote resolution: dynamic resolution first (no reconnect), then a
    // reconnect at the new size as fallback. Logs why something failed.
    static bool ApplySize(object ocx, uint w, uint h, uint scale)
    {
        if (scale < 100 || scale > 500) scale = 100;
        var attempts = new[] {
            new object[] { w, h, w, h, (uint)0, scale, (uint)100 },
            new object[] { w, h, (uint)0, (uint)0, (uint)0, scale, (uint)100 },
            new object[] { w, h, (uint)0, (uint)0, (uint)0, (uint)100, (uint)100 },
        };
        foreach (var a in attempts)
        {
            try { Call(ocx, "UpdateSessionDisplaySettings", a); return true; }
            catch (Exception ex) { Log("UpdateSessionDisplaySettings " + w + "x" + h + " scale " + a[5] + ": " + Describe(ex)); }
        }
        try { Call(ocx, "Reconnect", w, h); Log("Reconnect " + w + "x" + h); return true; }
        catch (Exception ex) { Log("Reconnect " + w + "x" + h + ": " + Describe(ex)); }
        return false;
    }

    static T Await<T>(IAsyncOperation<T> op)
    {
        while (op.Status == AsyncStatus.Started) System.Threading.Thread.Sleep(30);
        return op.GetResults();
    }

    // Windows Hello: "check" prints the availability, otherwise the result of
    // the verification (Verified, Canceled, …).
    // Binds the Hello dialog to the Raxoon window, so Windows shows it in front.
    [ComImport, Guid("39E050C3-4E74-441A-8DC0-B81104DF949C"), InterfaceType(ComInterfaceType.InterfaceIsIInspectable)]
    interface IUserConsentVerifierInterop
    {
        IAsyncOperation<UserConsentVerificationResult> RequestVerificationForWindowAsync(
            IntPtr appWindow, [MarshalAs(UnmanagedType.HString)] string message, [In] ref Guid riid);
    }

    [DllImport("combase.dll", PreserveSig = false)]
    static extern void RoGetActivationFactory(
        [MarshalAs(UnmanagedType.HString)] string classId, [In] ref Guid iid,
        [MarshalAs(UnmanagedType.Interface)] out object factory);

    // Asks bound to the Raxoon window; when that fails (at the call or later),
    // it asks again without the binding.
    static UserConsentVerificationResult RequestVerification(string message, IntPtr hwnd)
    {
        if (hwnd != IntPtr.Zero && IsWindow(hwnd))
        {
            try
            {
                var iid = new Guid("39E050C3-4E74-441A-8DC0-B81104DF949C");
                object f;
                RoGetActivationFactory("Windows.Security.Credentials.UI.UserConsentVerifier", ref iid, out f);
                var riid = new Guid("FD596FFD-2318-558F-9DBE-D21DF43764A5"); // IAsyncOperation<UserConsentVerificationResult>
                return Await(((IUserConsentVerifierInterop)f).RequestVerificationForWindowAsync(hwnd, message, ref riid));
            }
            catch (Exception ex) { Log("Hello mit Fensterbindung: " + Describe(ex)); }
        }
        return Await(UserConsentVerifier.RequestVerificationAsync(message));
    }

    static int Verify(string mode, string message, string hwnd)
    {
        try
        {
            var avail = Await(UserConsentVerifier.CheckAvailabilityAsync());
            if (mode == "check" || avail != UserConsentVerifierAvailability.Available)
            {
                Console.Out.WriteLine(avail.ToString());
                return 0;
            }
            var res = RequestVerification(message != "" ? message : "Raxoon entsperren", HwndOf(hwnd));
            Console.Out.WriteLine(res.ToString());
            return 0;
        }
        catch (Exception ex)
        {
            Log("Hello: " + Describe(ex));
            Console.Out.WriteLine("Error " + Describe(ex));
            return 1;
        }
    }

    static IntPtr HwndOf(string s)
    {
        long n;
        return long.TryParse(s, out n) ? new IntPtr(n) : IntPtr.Zero;
    }

    static Dictionary<string, string> Parse(string[] args)
    {
        var d = new Dictionary<string, string>(StringComparer.OrdinalIgnoreCase);
        foreach (var a in args)
        {
            int i = a.IndexOf('=');
            if (i > 0) d[a.Substring(0, i)] = a.Substring(i + 1);
        }
        return d;
    }

    static int Int(Dictionary<string, string> d, string k, int def)
    {
        string v; int n;
        return d.TryGetValue(k, out v) && int.TryParse(v, out n) ? n : def;
    }

    static string Str(Dictionary<string, string> d, string k)
    {
        string v;
        return d.TryGetValue(k, out v) ? v : "";
    }

    [STAThread]
    static int Main(string[] args)
    {
        try { SetProcessDpiAwarenessContext(new IntPtr(-4)); } catch { } // per-monitor v2
        // UTF-8 on the pipes (a GUI exe has no console code page to rely on).
        var utf8 = new System.Text.UTF8Encoding(false);
        Console.SetOut(new System.IO.StreamWriter(Console.OpenStandardOutput(), utf8) { AutoFlush = true });
        Console.SetError(new System.IO.StreamWriter(Console.OpenStandardError(), utf8) { AutoFlush = true });
        var o = Parse(args);
        if (Str(o, "verify") != "") return Verify(Str(o, "verify"), Str(o, "message"), Str(o, "hwnd"));
        string password = "";
        try { password = Console.In.ReadLine() ?? ""; } catch { }

        Application.EnableVisualStyles();
        bool window = Str(o, "window") == "1";
        int width = Int(o, "width", 1280), height = Int(o, "height", 800), scale = Int(o, "scale", 100);
        var form = new Form
        {
            Text = Str(o, "title") != "" ? Str(o, "title") : Str(o, "server"),
            FormBorderStyle = window ? FormBorderStyle.Sizable : FormBorderStyle.None,
            ShowInTaskbar = window,
            StartPosition = window ? FormStartPosition.CenterScreen : FormStartPosition.Manual,
            Size = new Size(Math.Max(width, 200), Math.Max(height, 200)),
            BackColor = Color.Black,
        };
        if (!window) form.Location = new Point(-32000, -32000); // moved into the tab by the explorer

        // The control needs a live container window before it can be created.
        var unused = form.Handle;
        RdpAx ax = null;
        object ocx = null;
        string lastError = "";
        foreach (var id in Clsids)
        {
            RdpAx a = null;
            try
            {
                a = new RdpAx(id) { Dock = DockStyle.Fill };
                ((System.ComponentModel.ISupportInitialize)a).BeginInit();
                form.Controls.Add(a);
                ((System.ComponentModel.ISupportInitialize)a).EndInit();
                a.CreateControl();
                ocx = a.Ocx;
                if (ocx != null) { ax = a; break; }
                lastError = id + ": kein Objekt";
            }
            catch (Exception ex) { lastError = id + ": " + ex.Message; }
            if (a != null) { form.Controls.Remove(a); a.Dispose(); }
        }
        if (ocx == null)
        {
            Console.Error.WriteLine("Remote-Desktop-Steuerelement nicht verfügbar (" + lastError + ")");
            return 2;
        }
        if (Str(o, "selftest") == "1")
        {
            object adv0 = null;
            try { adv0 = Get(ocx, "AdvancedSettings9"); } catch { }
            Console.Out.WriteLine("control ok; ClearTextPassword settable: " + (adv0 != null && TrySet(adv0, "ClearTextPassword", "x")));
            // Reachable through IDispatch? Unconnected the control answers E_UNEXPECTED (0x8000FFFF).
            try { Call(ocx, "UpdateSessionDisplaySettings", (uint)800, (uint)600, (uint)800, (uint)600, (uint)0, (uint)100, (uint)100); }
            catch (Exception ex) { Console.Out.WriteLine("UpdateSessionDisplaySettings: " + Describe(ex)); }
            try { Call(ocx, "Reconnect", (uint)800, (uint)600); }
            catch (Exception ex) { Console.Out.WriteLine("Reconnect: " + Describe(ex)); }
            return 0;
        }

        object adv = null;
        try
        {
            Set(ocx, "Server", Str(o, "server"));
            if (Str(o, "user") != "") Set(ocx, "UserName", Str(o, "user"));
            if (Str(o, "domain") != "") Set(ocx, "Domain", Str(o, "domain"));
            TrySet(ocx, "DesktopWidth", Math.Max(width, 200));
            TrySet(ocx, "DesktopHeight", Math.Max(height, 200));
            TrySet(ocx, "ColorDepth", 32);

            foreach (var n in new[] { "AdvancedSettings9", "AdvancedSettings8", "AdvancedSettings7", "AdvancedSettings2" })
            {
                try { adv = Get(ocx, n); if (adv != null) break; } catch { }
            }
            if (adv != null)
            {
                TrySet(adv, "RDPPort", Int(o, "port", 3389));
                if (password != "") TrySet(adv, "ClearTextPassword", password);
                TrySet(adv, "EnableCredSspSupport", true);
                TrySet(adv, "AuthenticationLevel", 2);       // warn on certificate problems
                TrySet(adv, "RedirectClipboard", true);
                TrySet(adv, "EnableAutoReconnect", true);
                TrySet(adv, "SmartSizing", false);
                TrySet(adv, "ContainerHandledFullScreen", 1);
                TrySet(adv, "DisplayConnectionBar", false);
            }
            password = null;
        }
        catch (Exception ex)
        {
            Console.Error.WriteLine("Konfiguration fehlgeschlagen: " + ex.Message);
            return 3;
        }

        // The session follows the window size: while dragging the picture is
        // stretched (smart sizing), afterwards the remote resolution is set.
        bool connected = false;
        uint lastW = 0, lastH = 0;
        var resize = new Timer { Interval = 500 };
        resize.Tick += (s, e) =>
        {
            resize.Stop();
            if (!connected) return;
            uint w = (uint)Math.Max(200, ax.Width), h = (uint)Math.Max(200, ax.Height);
            if (w == lastW && h == lastH) { if (adv != null) TrySet(adv, "SmartSizing", false); return; }
            if (ApplySize(ocx, w, h, (uint)scale)) { lastW = w; lastH = h; }
            if (adv != null) TrySet(adv, "SmartSizing", false);
        };
        form.Resize += (s, e) =>
        {
            if (connected && adv != null) TrySet(adv, "SmartSizing", true);
            resize.Stop();
            resize.Start();
        };

        // No interop assembly for events: watch the connection state instead.
        var poll = new Timer { Interval = 500 };
        var started = DateTime.Now;
        IntPtr me = form.Handle, host = IntPtr.Zero;
        poll.Tick += (s, e) =>
        {
            // Embedded: end together with the explorer window (also after a crash).
            if (!window)
            {
                if (!IsWindow(me)) { Application.Exit(); return; }
                IntPtr p = GetParent(me);
                if (p != IntPtr.Zero) host = p;
                if (host != IntPtr.Zero && (p == IntPtr.Zero || !IsWindow(host))) { form.Close(); return; }
            }
            int st = 0;
            try { st = Convert.ToInt32(Get(ocx, "Connected")); } catch { }
            if (st == 1 && !connected)
            {
                connected = true;
                lastW = (uint)Math.Max(200, Int(o, "width", 0)); lastH = (uint)Math.Max(200, Int(o, "height", 0));
                resize.Start(); // the tab may have changed size while connecting
            }
            if (st == 0 && (connected || (DateTime.Now - started).TotalSeconds > 3))
            {
                poll.Stop();
                if (!connected)
                {
                    int ext = 0;
                    try { ext = Convert.ToInt32(Get(ocx, "ExtendedDisconnectReason")); } catch { }
                    Console.Error.WriteLine("Verbindung nicht möglich" + (ext != 0 ? " (Code " + ext + ")" : ""));
                    Environment.ExitCode = 1;
                }
                form.Close();
            }
        };

        form.Shown += (s, e) =>
        {
            // Tell the explorer which window to embed (it is owned by a hidden
            // WinForms window and therefore not findable by enumeration).
            if (!window) { Console.Out.WriteLine("hwnd=" + form.Handle.ToInt64()); Console.Out.Flush(); }
            try { Call(ocx, "Connect"); }
            catch (Exception ex) { Console.Error.WriteLine("Verbinden fehlgeschlagen: " + ex.Message); Environment.ExitCode = 4; form.Close(); return; }
            poll.Start();
        };
        Application.Run(form);
        return Environment.ExitCode;
    }
}
