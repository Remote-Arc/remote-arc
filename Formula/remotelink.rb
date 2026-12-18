class Remotelink < Formula
  desc "Controlled remote computer access for AI"
  homepage "https://remotearc.app"
  version "0.9.4"
  conflicts_with "remotelink-go", because: "both install remotelink"

  on_macos do
    on_arm do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.4/remotelink-v0.9.4-darwin-arm64", using: :nounzip
      sha256 "510b31d76273ea855daab7e222ae1492853c778d05acc3fef9db677869c11310"
    end
    on_intel do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.4/remotelink-v0.9.4-darwin-amd64", using: :nounzip
      sha256 "6f96f68dd4ecee3a13640f58bc40dc78632bbaded38babda647739d755cc6399"
    end
  end
  on_linux do
    on_arm do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.4/remotelink-v0.9.4-linux-arm64", using: :nounzip
      sha256 "445e47a1277776a2a82336bdb61e7192c301d5a2fe613f41c2ccaaabcd612e39"
    end
    on_intel do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.4/remotelink-v0.9.4-linux-amd64", using: :nounzip
      sha256 "f845109081764d1a679fd9e8d610dc3bdc0b72e6745591ba895be4c4a8ac5425"
    end
  end

  def install
    bin.install Dir["remotelink-v*"].first => "remotelink"
    chmod 0755, bin/"remotelink"
  end

  test do
    assert_equal "0.9.4", shell_output("#{bin}/remotelink --version").strip
  end
end
