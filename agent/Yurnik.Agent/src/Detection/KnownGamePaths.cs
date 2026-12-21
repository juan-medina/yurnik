// SPDX-FileCopyrightText: 2026 Juan Medina
// SPDX-License-Identifier: MIT

namespace Yurnik.Agent.Detection;

/// <summary>
/// Path substrings under which third-party launchers install games. Used as
/// a last-resort signal for games not in Discord's detectable list (e.g. new
/// or niche titles). Deliberately excludes generic locations like a bare
/// "Program Files\&lt;name&gt;", which are indistinguishable from any other app.
/// </summary>
static class KnownGamePaths
{
    static readonly string WindowsDirPrefix =
        NormalizeDirPrefix(Environment.GetFolderPath(Environment.SpecialFolder.Windows));

    static readonly string[] Markers =
    [
        "\\steamapps\\common\\",
        "\\epic games\\",
        "\\ubisoft\\",
        "\\rockstar games\\",
        "\\battle.net\\",
        "\\ea games\\",
        "\\gog galaxy\\games\\",
    ];

    public static bool IsWindowsSystemPath(string exePath) =>
        IsWindowsSystemPath(exePath, WindowsDirPrefix);

    internal static bool IsWindowsSystemPath(string exePath, string windowsDir)
    {
        var prefix = NormalizeDirPrefix(windowsDir);
        if (string.IsNullOrEmpty(prefix) || string.IsNullOrWhiteSpace(exePath))
            return false;

        var normalizedPath = exePath.Replace('/', '\\');
        return normalizedPath.StartsWith(prefix, StringComparison.OrdinalIgnoreCase);
    }

    public static bool IsKnownGamePath(string exePath)
    {
        if (string.IsNullOrWhiteSpace(exePath) || IsWindowsSystemPath(exePath))
            return false;

        var normalized = exePath.Replace('/', '\\');
        return Array.Exists(Markers, m => normalized.Contains(m, StringComparison.OrdinalIgnoreCase))
            || IsUnrealShippingBinary(normalized);
    }

    static bool IsUnrealShippingBinary(string normalizedPath)
    {
        var fileName = Path.GetFileName(normalizedPath);
        const string win64Suffix = "-win64-shipping.exe";
        const string winGdkSuffix = "-wingdk-shipping.exe";

        if (normalizedPath.Contains("\\binaries\\win64\\", StringComparison.OrdinalIgnoreCase)
            && fileName.EndsWith(win64Suffix, StringComparison.OrdinalIgnoreCase)
            && fileName.Length > win64Suffix.Length)
        {
            return true;
        }

        if ((normalizedPath.Contains("\\binaries\\wingdk\\", StringComparison.OrdinalIgnoreCase)
                || normalizedPath.Contains("\\binaries\\win64\\", StringComparison.OrdinalIgnoreCase))
            && fileName.EndsWith(winGdkSuffix, StringComparison.OrdinalIgnoreCase)
            && fileName.Length > winGdkSuffix.Length)
        {
            return true;
        }

        return false;
    }

    static string NormalizeDirPrefix(string dir)
    {
        if (string.IsNullOrWhiteSpace(dir))
            return string.Empty;

        return dir.Replace('/', '\\').TrimEnd('\\') + "\\";
    }
}
