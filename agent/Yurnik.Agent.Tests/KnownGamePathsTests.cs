// SPDX-FileCopyrightText: 2026 Juan Medina
// SPDX-License-Identifier: MIT

using Yurnik.Agent.Detection;
using Xunit;

namespace Yurnik.Agent.Tests;

public class KnownGamePathsTests
{
    [Theory]
    [InlineData(@"C:\Program Files (x86)\Steam\steamapps\common\Starfield\Starfield.exe")]
    [InlineData(@"C:\Program Files\Epic Games\Fortnite\FortniteClient.exe")]
    [InlineData(@"D:\Games\Ubisoft\Ubisoft Game Launcher\AC Mirage\ACMirage.exe")]
    [InlineData(@"C:\Program Files\Rockstar Games\Grand Theft Auto V\GTA5.exe")]
    public void IsKnownGamePath_MatchesKnownLauncherDirectories(string exePath)
    {
        Assert.True(KnownGamePaths.IsKnownGamePath(exePath));
    }

    [Theory]
    [InlineData(@"C:\Program Files\SilverPalaceLauncherGlobal\Silver Palace\SilverPalace\Binaries\Win64\SilverPalaceClient-Win64-Shipping.exe")]
    [InlineData(@"C:\XboxGames\SomeGame\Content\Game\Binaries\WinGDK\MyGame-WinGDK-Shipping.exe")]
    [InlineData(@"D:\Games\SomeGame\Game\Binaries\Win64\MyGame-WinGDK-Shipping.exe")]
    public void IsKnownGamePath_MatchesUnrealShippingBinaries(string exePath)
    {
        Assert.True(KnownGamePaths.IsKnownGamePath(exePath));
    }

    [Theory]
    [InlineData(@"C:\Program Files\SomeApp\app.exe")]
    [InlineData(@"C:\Windows\System32\notepad.exe")]
    [InlineData(@"C:\Program Files\SomeApp\MyApp-Win64-Shipping.exe")]
    [InlineData(@"C:\Games\SomeGame\Binaries\Win64\CrashReportClient.exe")]
    [InlineData(@"C:\Games\SomeGame\Binaries\Win64\-Win64-Shipping.exe")]
    public void IsKnownGamePath_DoesNotMatchGenericInstallLocations(string exePath)
    {
        Assert.False(KnownGamePaths.IsKnownGamePath(exePath));
    }

    [Theory]
    [InlineData(@"C:\Windows\System32\notepad.exe")]
    [InlineData(@"C:\Windows\SysWOW64\cmd.exe")]
    [InlineData(@"c:\windows\explorer.exe")]
    public void IsWindowsSystemPath_MatchesWindowsDirectory(string exePath)
    {
        Assert.True(KnownGamePaths.IsWindowsSystemPath(exePath, @"C:\Windows"));
    }

    [Theory]
    [InlineData(@"C:\Program Files\WindowsApps\SomeGame\Game.exe")]
    [InlineData(@"C:\WindowsGames\MyGame\Game.exe")]
    [InlineData(@"C:\Games\MyGame\Game.exe")]
    public void IsWindowsSystemPath_RejectsNonWindowsDirectories(string exePath)
    {
        Assert.False(KnownGamePaths.IsWindowsSystemPath(exePath, @"C:\Windows"));
    }
}
