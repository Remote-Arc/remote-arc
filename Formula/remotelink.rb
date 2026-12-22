class Remotelink < Formula
  desc "Controlled remote computer access for AI"
  homepage "https://remotearc.app"
  version "0.9.7"
  conflicts_with "remotelink-go", because: "both install remotelink"

  on_macos do
    on_arm do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.7/remotelink-v0.9.7-darwin-arm64", using: :nounzip
      sha256 "12391c0794bce0fcd00bab191a1290ef1aaf091ac24ba9d03db123ed043c774e"
    end
    on_intel do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.7/remotelink-v0.9.7-darwin-amd64", using: :nounzip
      sha256 "7d8d64f16fd474d413a615b74035bd2db3f679620637557fd2c37e43b38474b1"
    end
  end
  on_linux do
    on_arm do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.7/remotelink-v0.9.7-linux-arm64", using: :nounzip
      sha256 "a33578205e01b281a9ae4c333015789bd1ed14138a05075d6629534bf7431e73"
    end
    on_intel do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.7/remotelink-v0.9.7-linux-amd64", using: :nounzip
      sha256 "aca39b66972c8c563845f328914c94f4543c4bb294f9825ea40ea772923ecd30"
    end
  end

  def install
    bin.install Dir["remotelink-v*"].first => "remotelink"
    chmod 0755, bin/"remotelink"
  end

  test do
    assert_equal "0.9.7", shell_output("#{bin}/remotelink --version").strip
  end
end
