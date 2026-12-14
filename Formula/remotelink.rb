class Remotelink < Formula
  desc "Controlled remote computer access for AI"
  homepage "https://remotearc.app"
  version "0.9.2"
  conflicts_with "remotelink-go", because: "both install remotelink"

  on_macos do
    on_arm do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.2/remotelink-v0.9.2-darwin-arm64", using: :nounzip
      sha256 "31209344330703042a0da0b7a2f675e0c453959fd92a95dfb31776d550dc1b26"
    end
    on_intel do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.2/remotelink-v0.9.2-darwin-amd64", using: :nounzip
      sha256 "3b9c80db3917b490feeb6b97d2aec43263cd4ac92331792c9c066e0ac0b85bb9"
    end
  end
  on_linux do
    on_arm do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.2/remotelink-v0.9.2-linux-arm64", using: :nounzip
      sha256 "4d0182de860302c2c1238deddaf332e46b998ad1cc4d110c711a52e1353db9e1"
    end
    on_intel do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.2/remotelink-v0.9.2-linux-amd64", using: :nounzip
      sha256 "924181085d30c4036c96cf5c5d9cd552941dc2904d99933e7a6a5a775e33d57f"
    end
  end

  def install
    bin.install Dir["remotelink-v*"].first => "remotelink"
    chmod 0755, bin/"remotelink"
  end

  test do
    assert_equal "0.9.2", shell_output("#{bin}/remotelink --version").strip
  end
end
