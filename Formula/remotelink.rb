class Remotelink < Formula
  desc "Controlled remote computer access for AI"
  homepage "https://remotearc.app"
  version "0.9.3"
  conflicts_with "remotelink-go", because: "both install remotelink"

  on_macos do
    on_arm do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.3/remotelink-v0.9.3-darwin-arm64", using: :nounzip
      sha256 "fb2afa2fb05a0fdb84365c0fb70c6505348d219a9e722bf4dc53460b81239e30"
    end
    on_intel do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.3/remotelink-v0.9.3-darwin-amd64", using: :nounzip
      sha256 "7dfbfebcea17ec98b10f9999eda1043d8e5cbcbb79759af9b197b28670da2ae5"
    end
  end
  on_linux do
    on_arm do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.3/remotelink-v0.9.3-linux-arm64", using: :nounzip
      sha256 "ae2adcf07f69d024dd093caa5e473543e6716f640666b4e6b9a1821b8eedc39b"
    end
    on_intel do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.3/remotelink-v0.9.3-linux-amd64", using: :nounzip
      sha256 "df9b246a88684df5070908af547f3f6d95a1c446212eaf46ecf63ef80ce4cacc"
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
