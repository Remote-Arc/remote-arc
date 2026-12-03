class Remotelink < Formula
  desc "Controlled remote computer access for AI"
  homepage "https://remotearc.app"
  version "0.8.2"
  conflicts_with "remotelink-go", because: "both install remotelink"

  on_macos do
    on_arm do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.8.2/remotelink-v0.8.2-darwin-arm64", using: :nounzip
      sha256 "9d29285728088b01ba95ba171e6f35eb1feccedb2768efa1f09355b9f6c6e18b"
    end
    on_intel do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.8.2/remotelink-v0.8.2-darwin-amd64", using: :nounzip
      sha256 "4f46e57dcea055e7b9626142e530fff542f5c7db009960a18a8625e69ad45762"
    end
  end
  on_linux do
    on_arm do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.8.2/remotelink-v0.8.2-linux-arm64", using: :nounzip
      sha256 "192dd1ce580100f1aa1a552505ff34ebc1bffce384072239a5d0dfe319bd37c8"
    end
    on_intel do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.8.2/remotelink-v0.8.2-linux-amd64", using: :nounzip
      sha256 "092bd620ba2a95d159965364fd49e742aebd70a888c2e4b047e327ebc2c5adf0"
    end
  end

  def install
    bin.install Dir["remotelink-v*"].first => "remotelink"
    chmod 0755, bin/"remotelink"
  end

  test do
    assert_equal "0.8.2", shell_output("#{bin}/remotelink --version").strip
  end
end
