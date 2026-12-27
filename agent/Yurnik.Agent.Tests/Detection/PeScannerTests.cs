// SPDX-FileCopyrightText: 2026 Juan Medina
// SPDX-License-Identifier: MIT

using Yurnik.Agent.Detection;
using Xunit;

namespace Yurnik.Agent.Tests.Detection;

public class PeScannerTests
{
    [Theory]
    [InlineData("xinput1_4.dll")]
    [InlineData("XInput1_3.DLL")]
    [InlineData("dinput8.dll")]
    [InlineData("UnityPlayer.dll")]
    [InlineData("fmod.dll")]
    [InlineData("steam_api64.dll")]
    [InlineData("gameinput.dll")]
    [InlineData("sdl3.dll")]
    [InlineData("GameAssembly.dll")]
    [InlineData("CrySystem.dll")]
    [InlineData("AkSoundEngineDLL.dll")]
    [InlineData("EOSSDK-Win64-Shipping.dll")]
    [InlineData("EOSSDK-Win32-Shipping.dll")]
    public void HasGameImports_MatchesTargetDllsCaseInsensitively(string gameDll)
    {
        var imports = new[] { "kernel32.dll", "user32.dll", gameDll, "advapi32.dll" };
        Assert.True(PeScanner.HasGameImports(imports));
    }

    [Fact]
    public void HasGameImports_RejectsNonGameDlls()
    {
        var imports = new[] { "kernel32.dll", "d3d11.dll", "opengl32.dll", "vulkan-1.dll", "shell32.dll", "gdi32.dll" };
        Assert.False(PeScanner.HasGameImports(imports));
    }

    [Fact]
    public void HasGameImports_EmptyOrNullRejects()
    {
        Assert.False(PeScanner.HasGameImports(Array.Empty<string>()));
    }

    [Fact]
    public void HasGameDllInFolder_DetectsTargetDllInSameDirectory()
    {
        var tempDir = Path.Combine(Path.GetTempPath(), $"yurnik_pe_test_{Guid.NewGuid():N}");
        Directory.CreateDirectory(tempDir);
        try
        {
            var exePath = Path.Combine(tempDir, "game.exe");
            File.WriteAllText(exePath, "");
            File.WriteAllText(Path.Combine(tempDir, "EOSSDK-Win64-Shipping.dll"), "");

            Assert.True(PeScanner.HasGameDllInFolder(exePath));
        }
        finally
        {
            Directory.Delete(tempDir, recursive: true);
        }
    }

    [Theory]
    [InlineData("d3d11.dll")]
    [InlineData("vulkan-1.dll")]
    public void HasGameDllInFolder_RejectsNonGameDlls(string dllName)
    {
        var tempDir = Path.Combine(Path.GetTempPath(), $"yurnik_pe_test_{Guid.NewGuid():N}");
        Directory.CreateDirectory(tempDir);
        try
        {
            var exePath = Path.Combine(tempDir, "app.exe");
            File.WriteAllText(exePath, "");
            File.WriteAllText(Path.Combine(tempDir, dllName), "");

            Assert.False(PeScanner.HasGameDllInFolder(exePath));
        }
        finally
        {
            Directory.Delete(tempDir, recursive: true);
        }
    }

    [Fact]
    public void HasGameDllInFolder_DoesNotScanSubfolders()
    {
        var tempDir = Path.Combine(Path.GetTempPath(), $"yurnik_pe_test_{Guid.NewGuid():N}");
        var subDir = Path.Combine(tempDir, "nested");
        Directory.CreateDirectory(subDir);
        try
        {
            var exePath = Path.Combine(tempDir, "game.exe");
            File.WriteAllText(exePath, "");
            File.WriteAllText(Path.Combine(subDir, "UnityPlayer.dll"), "");

            Assert.False(PeScanner.HasGameDllInFolder(exePath));
        }
        finally
        {
            Directory.Delete(tempDir, recursive: true);
        }
    }

    [Fact]
    public void HasGameDllInFolder_SkipsWindowsSystemPath()
    {
        var notepadPath = Path.Combine(
            Environment.GetFolderPath(Environment.SpecialFolder.Windows),
            "System32",
            "notepad.exe");

        Assert.False(PeScanner.HasGameDllInFolder(notepadPath));
    }

    [Theory]
    [InlineData("")]
    [InlineData(@"C:\DoesNotExist\MissingFolder\game.exe")]
    public void HasGameDllInFolder_RejectsEmptyOrMissingPath(string exePath)
    {
        Assert.False(PeScanner.HasGameDllInFolder(exePath));
    }
}
