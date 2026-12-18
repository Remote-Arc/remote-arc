class Remotelink < Formula
  desc "Controlled remote computer access for AI"
  homepage "https://remotearc.app"
  version "0.9.5"
  conflicts_with "remotelink-go", because: "both install remotelink"

  on_macos do
    on_arm do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.5/remotelink-v0.9.5-darwin-arm64", using: :nounzip
      sha256 "e2c6048fcfbe3be6bc5f3c0cb4702cabebe865546d4e6da5abfb25dd2208a5c7"
    end
    on_intel do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.5/remotelink-v0.9.5-darwin-amd64", using: :nounzip
      sha256 "1ebacab96166a4f42001b9678377976c1d362215796c02c543090f70d3a1efd5"
    end
  end
  on_linux do
    on_arm do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.5/remotelink-v0.9.5-linux-arm64", using: :nounzip
      sha256 "0775f4dbe32cc0bf2ae992f7702ddb7b3b229ba97c44150915267cf16b61ce84"
    end
    on_intel do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.5/remotelink-v0.9.5-linux-amd64", using: :nounzip
      sha256 "8448b1d62e02279634cce3f160604bb938effd892f3ec900781e5225a20cee3a"
    end
  end

  def install
    bin.install Dir["remotelink-v*"].first => "remotelink"
    chmod 0755, bin/"remotelink"
  end

  test do
    assert_equal "0.9.5", shell_output("#{bin}/remotelink --version").strip
  end
end
