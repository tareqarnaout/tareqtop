Name:           tareqtop
Version:        0.1.0
Release:        2%{?dist}
Summary:        Modern Linux process monitor for the terminal

# TareqTop is built as a stripped, CGO-free Go binary. Do not ask RPM's
# find-debuginfo tooling to emit an empty debugsource subpackage.
%global debug_package %{nil}

License:        LicenseRef-Proprietary
Source0:        %{name}-%{version}.tar.gz

BuildRequires:  golang >= 1.25
ExclusiveArch:  x86_64 aarch64 ppc64le s390x riscv64

%description
TareqTop is a keyboard-first Linux process monitor inspired by htop and
Mission Center. It displays live CPU, memory, disk, network, and process
statistics in a readable terminal interface.

%prep
%autosetup -n %{name}-%{version}

%build
export CGO_ENABLED=0
go build \
    -mod=vendor \
    -buildvcs=false \
    -trimpath \
    -ldflags="-s -w" \
    -o %{name} .

%check
go test -mod=vendor ./...

%install
install -Dpm 0755 %{name} %{buildroot}%{_bindir}/%{name}

%files
%doc README.md
%{_bindir}/%{name}

%changelog
* Tue Aug 04 2026 Tareq <tareq@localhost> - 0.1.0-2
- Harden process handling and update dependencies

* Tue Aug 04 2026 Tareq <tareq@localhost> - 0.1.0-1
- Initial RPM package
