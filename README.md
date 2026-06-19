# FolderCast

実行したフォルダ直下のファイルを HTTP で配信するシングルバイナリツールです。
社内などプライベートネットワーク上のサーバ間でのファイル転送を簡略化します。

- **ダウンロード専用**（アップロードなし）
- **認証なし**（同一ネットワーク内向け）
- **実行フォルダ直下のファイルのみ**配信（サブフォルダは辿りません）
- **実行中の自分自身（exe）は一覧・取得から自動除外**
- 外部依存ゼロ・ランタイム不要（ビルド済み exe を配布）
- 受信側は専用ツール不要（ブラウザ / `curl` / `wget` / PowerShell）

## ダウンロード（Windows）

ビルド不要で使えます。GitHub Releases から最新版の `FolderCast.exe` を取得してください。

- リリース一覧: <https://github.com/hmmf022/folder-cast/releases/latest>
- 上記ページの **Assets** にある `FolderCast.exe` をダウンロード

ダウンロードした `FolderCast.exe` を**配信したいファイルが入ったフォルダに置いてダブルクリック**
するだけで起動します（詳しくは下記「使い方」）。

## ビルド

自分でビルドする場合のみ。Go 1.26 以降が必要です。

```sh
# Linux/Mac 版
go build -o FolderCast .

# Windows 用 exe をクロスビルド（開発機が Linux/Mac でも可）
GOOS=windows GOARCH=amd64 go build -o FolderCast.exe .
```

## 使い方

配信側：配信したいファイルが入ったフォルダに実行ファイルを置いて起動します。

```sh
./FolderCast                     # Linux/Mac
FolderCast.exe                   # Windows（ダブルクリックでも可）
```

起動すると、相手に渡せるアクセス URL が表示されます。

```
FolderCast — フォルダ内ファイル配信
  配信フォルダ : /srv/dumps
  除外(自分)   : FolderCast.exe
  アクセス URL :
    http://192.168.10.23:8080/
  停止する場合は Ctrl+C
```

受信側：

```sh
# ブラウザ
# http://192.168.10.23:8080/ を開いてクリック

# curl（-O で元のファイル名のまま保存。途中で切れても -C - で再開可能）
curl -O http://192.168.10.23:8080/files/dump.sql
curl -C - -O http://192.168.10.23:8080/files/dump.sql

# wget
wget http://192.168.10.23:8080/files/dump.sql

# PowerShell
Invoke-WebRequest http://192.168.10.23:8080/files/dump.sql -OutFile dump.sql

# ファイル名一覧だけ取得（スクリプト連携用）
curl -s http://192.168.10.23:8080/list
```

## オプション

| フラグ | 既定値 | 説明 |
| --- | --- | --- |
| `-port` | `8080` | 待ち受けポート |
| `-dir` | 実行ファイルのあるフォルダ | 配信元フォルダを明示指定する場合 |

```sh
FolderCast.exe -port 9000 -dir D:\share
```

## 補足

- **ファイルサイズ・転送時間ともに無制限**です。数GB級の生ログや DB ダンプもストリーミング
  送出され、転送途中で切断されません（HTTP Range 対応で途中再開も可能）。
- Windows で初回起動時に **Windows ファイアウォールの許可ダイアログ** が出ることがあります。
  同一ネットワークからアクセスさせる場合は「プライベートネットワーク」で許可してください。
- 認証はありません。アクセスできるのは同一ネットワーク上の到達可能な相手に限られます。
  意図しない範囲に公開しないよう、配信フォルダの中身に注意してください。

## ライセンス

[MIT License](LICENSE)
