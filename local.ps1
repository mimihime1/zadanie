param([ValidateSet("start","stop","migrate","run","install")]$Action="run")
$ErrorActionPreference="Stop"
Set-Location $PSScriptRoot
function Invoke-CheckedCommand($Program,[string[]]$Arguments){
    & $Program @Arguments
    if($LASTEXITCODE -ne 0){throw "$Program failed ($LASTEXITCODE)"}
}
if($Action -eq "stop"){
    Invoke-CheckedCommand pg_ctl @("-D",".local/data","stop")
    exit
}
if(!(Test-Path .local/data/PG_VERSION)){
    if($Action -ne "install"){throw "Run install first"}
    New-Item -ItemType Directory .local -Force | Out-Null
    foreach($name in "admin","api"){
        if(!(Test-Path ".local/$name")){[guid]::NewGuid().ToString("N") | Set-Content ".local/$name" -Encoding ascii}
    }
    Invoke-CheckedCommand initdb @("-D",".local/data","-U","postgres","-A","scram-sha-256","--pwfile=.local/admin","-E","UTF8","--locale=C")
    Add-Content .local/data/postgresql.conf "port = 55432" -Encoding ascii
    Add-Content .local/data/postgresql.conf "listen_addresses = '127.0.0.1'" -Encoding ascii
}
pg_ctl -D .local/data status | Out-Null
if($LASTEXITCODE -ne 0){
    Invoke-CheckedCommand pg_ctl @("-D",".local/data","-l",".local/postgres.log","-t","240","start")
}
if($Action -eq "start"){exit}
$pw=Get-Content .local/api
if($Action -in "install","migrate"){
    $env:PGPASSWORD=Get-Content .local/admin
    $env:WORKSHOP_PASSWORD=$pw
    try{
        $db="workshop";$script="migrate.sql"
        if($Action -eq "install"){$db="postgres";$script="setup.sql"}
        Invoke-CheckedCommand psql @("-X","-h","127.0.0.1","-p","55432","-U","postgres","-d",$db,"-f",$script)
    }finally{$env:PGPASSWORD=$null;$env:WORKSHOP_PASSWORD=$null}
    exit
}
$env:DATABASE_URL="postgres://workshop_api:"+$pw+"@127.0.0.1:55432/workshop?sslmode=disable"
go run .
