class Remotelink < Formula
  desc "Controlled remote computer access for AI"
  homepage "https://remotearc.app"
  version "0.9.2"
  conflicts_with "remotelink-go", because: "both install remotelink"

  on_macos do
    on_arm do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.2/remotelink-v0.9.2-darwin-arm64", using: :nounzip
      sha256 "c3984eab1438bed354f25bd69912cdc39ebfa9087c856c46363a496f9948290a"
    end
    on_intel do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.2/remotelink-v0.9.2-darwin-amd64", using: :nounzip
      sha256 "4e38b79a2e48ce9dfe0a38b5f58d052af3ee738c5f22ffb48012966a0bad3ea2"
    end
  end
  on_linux do
    on_arm do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.2/remotelink-v0.9.2-linux-arm64", using: :nounzip
      sha256 "84d201242c89b036874e4ad341789268941a3660f4a84fdcd5991d1b09b88af0"
    end
    on_intel do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.2/remotelink-v0.9.2-linux-amd64", using: :nounzip
      sha256 "0243dde83fac518658716df397b15187d4be234e7d61918a0580ab1507debcc2"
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
