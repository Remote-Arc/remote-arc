class Remotelink < Formula
  desc "Controlled remote computer access for AI"
  homepage "https://remotearc.app"
  version "0.9.0"
  conflicts_with "remotelink-go", because: "both install remotelink"

  on_macos do
    on_arm do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.0/remotelink-v0.9.0-darwin-arm64", using: :nounzip
      sha256 "fe0125d4208ed07608a9fea6e3814e97e0288a4b5def8e0adaebd2eeeddf0606"
    end
    on_intel do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.0/remotelink-v0.9.0-darwin-amd64", using: :nounzip
      sha256 "fa95e382cacbccab5b9d2860cf3dc8211eff8029d7f0b0bd1269b964633f3600"
    end
  end
  on_linux do
    on_arm do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.0/remotelink-v0.9.0-linux-arm64", using: :nounzip
      sha256 "780aef737fff7fbd2c69bec76b747cc0dd2962f85165369d740ee304894d2210"
    end
    on_intel do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.0/remotelink-v0.9.0-linux-amd64", using: :nounzip
      sha256 "b803ca67c5af045835d45644e46faf0b524f11e9513d2cf65dd4f039e73f3e13"
    end
  end

  def install
    bin.install Dir["remotelink-v*"].first => "remotelink"
    chmod 0755, bin/"remotelink"
  end

  test do
    assert_equal "0.9.0", shell_output("#{bin}/remotelink --version").strip
  end
end
