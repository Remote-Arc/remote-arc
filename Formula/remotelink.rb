class Remotelink < Formula
  desc "Controlled remote computer access for AI"
  homepage "https://remotearc.app"
  version "0.9.1"
  conflicts_with "remotelink-go", because: "both install remotelink"

  on_macos do
    on_arm do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.1/remotelink-v0.9.1-darwin-arm64", using: :nounzip
      sha256 "7cf371cba8cc3c11f781a92b77133255e9458cd74b9d6692a2bcfdbb16097f95"
    end
    on_intel do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.1/remotelink-v0.9.1-darwin-amd64", using: :nounzip
      sha256 "4f2ce16485bc30b2c35aed6950700791834c1093391ebd610b4bbe11b5799ee1"
    end
  end
  on_linux do
    on_arm do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.1/remotelink-v0.9.1-linux-arm64", using: :nounzip
      sha256 "22da9c41185d9de9aa84ef25362b00490b6d25d2a48c62bb5a216e4093633117"
    end
    on_intel do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.1/remotelink-v0.9.1-linux-amd64", using: :nounzip
      sha256 "e7f487c756fe60420e7aec488ece47c0f5c3dc2e9c92fce7baad9d08909d2eab"
    end
  end

  def install
    bin.install Dir["remotelink-v*"].first => "remotelink"
    chmod 0755, bin/"remotelink"
  end

  test do
    assert_equal "0.9.1", shell_output("#{bin}/remotelink --version").strip
  end
end
