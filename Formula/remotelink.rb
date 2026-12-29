class Remotelink < Formula
  desc "Controlled remote computer access for AI"
  homepage "https://remotearc.app"
  version "2.0.0"
  conflicts_with "remotelink-go", because: "both install remotelink"

  on_macos do
    on_arm do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v2.0.0/remotelink-v2.0.0-darwin-arm64", using: :nounzip
      sha256 "c08e7955645daeb0490c2c4dca9c3d274ee753dbf5de53566d9cc1f4c226ee3d"
    end
    on_intel do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v2.0.0/remotelink-v2.0.0-darwin-amd64", using: :nounzip
      sha256 "d438ca5d70cfc1eadc1c0d30c4f149a1798822450a7b9e6dec615d338c075d35"
    end
  end
  on_linux do
    on_arm do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v2.0.0/remotelink-v2.0.0-linux-arm64", using: :nounzip
      sha256 "6ce1c8558a9d29c1b43010428c7c46e933cfc6d665066c3e8a86394eb6f2460d"
    end
    on_intel do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v2.0.0/remotelink-v2.0.0-linux-amd64", using: :nounzip
      sha256 "822aebe1b85cb8d9747976fd8d7e5bf99cbf295c1044067e65ad6a2190ef4f28"
    end
  end

  def install
    bin.install Dir["remotelink-v*"].first => "remotelink"
    chmod 0755, bin/"remotelink"
  end

  test do
    assert_equal "2.0.0", shell_output("#{bin}/remotelink --version").strip
  end
end
