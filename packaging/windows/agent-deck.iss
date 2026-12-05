#define AppVersion Trim(FileRead(FileOpen(SourcePath + "\..\..\VERSION")))
[Setup]
AppId=AgentDeck
AppName=AgentDeck
AppVersion={#AppVersion}
DefaultDirName={localappdata}\Programs\AgentDeck
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
OutputDir=..\..\build\release
OutputBaseFilename=AgentDeck-{#AppVersion}-windows-x64-setup
SetupIconFile=..\..\assets\windows\agent-deck.ico
UninstallDisplayIcon={app}\deck.exe
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
[Files]
Source: "..\..\build\deck.exe"; DestDir: "{app}"; Flags: ignoreversion
[Icons]
Name: "{userprograms}\AgentDeck"; Filename: "{app}\deck.exe"
