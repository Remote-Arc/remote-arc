class Remotelink < Formula
  desc "Controlled remote computer access for AI"
  homepage "https://remotearc.app"
  version "0.9.3"
  conflicts_with "remotelink-go", because: "both install remotelink"

  on_macos do
    on_arm do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.3/remotelink-v0.9.3-darwin-arm64", using: :nounzip
      sha256 "4aca089216e393f46cb72aa01aece2a78b3c13503aec189583c1271c7f486b82"
    end
    on_intel do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.3/remotelink-v0.9.3-darwin-amd64", using: :nounzip
      sha256 "1c44ffa258b5fda27bd311d54cce033d307775460f3a4e065a3958d0e600ea83"
    end
  end
  on_linux do
    on_arm do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.3/remotelink-v0.9.3-linux-arm64", using: :nounzip
      sha256 "a874f57d3937721511b92e7220a99d2e5127a7292da19c1f4212e4b93f97095b"
    end
    on_intel do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.3/remotelink-v0.9.3-linux-amd64", using: :nounzip
      sha256 "5fde8277fd32f1b48b8c94ca0f6638e554501128084ee27cd37cfdb082e79787"
    end
  end

  def install
    bin.install Dir["remotelink-v*"].first => "remotelink"
    chmod 0755, bin/"remotelink"
  end

  test do
    assert_equal "0.9.3", shell_output("#{bin}/remotelink --version").strip
  end
end
