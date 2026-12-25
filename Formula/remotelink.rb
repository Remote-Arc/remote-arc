class Remotelink < Formula
  desc "Controlled remote computer access for AI"
  homepage "https://remotearc.app"
  version "0.9.9"
  conflicts_with "remotelink-go", because: "both install remotelink"

  on_macos do
    on_arm do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.9/remotelink-v0.9.9-darwin-arm64", using: :nounzip
      sha256 "b415d45d2bc1cfd404446e308a8e8da8549cec69d2bf66ad9a6a31a646d428bf"
    end
    on_intel do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.9/remotelink-v0.9.9-darwin-amd64", using: :nounzip
      sha256 "3dbbbd94fbefc32c6de4f0eef80aaa5ed3e9db918bd230c109f38e3b04462422"
    end
  end
  on_linux do
    on_arm do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.9/remotelink-v0.9.9-linux-arm64", using: :nounzip
      sha256 "1ada55c5b988fced433cd4018d88b8ce6ae5a77d0a94881dbcc9406d6347b989"
    end
    on_intel do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.9/remotelink-v0.9.9-linux-amd64", using: :nounzip
      sha256 "8c1b68cb9a33e27e1e077ff72be3f7b34c27208ed0b11157337fb1911102f5e3"
    end
  end

  def install
    bin.install Dir["remotelink-v*"].first => "remotelink"
    chmod 0755, bin/"remotelink"
  end

  test do
    assert_equal "0.9.9", shell_output("#{bin}/remotelink --version").strip
  end
end
