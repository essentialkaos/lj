################################################################################

%define debug_package  %{nil}

################################################################################

Summary:        Tool for viewing JSON logs
Name:           lj
Version:        0.6.0
Release:        0%{?dist}
Group:          Applications/System
License:        Apache License, Version 2.0
URL:            https://kaos.sh/lj

Source0:        https://source.kaos.st/%{name}/%{name}-%{version}.tar.bz2

BuildRoot:      %{_tmppath}/%{name}-%{version}-%{release}-root-%(%{__id_u} -n)

BuildRequires:  golang >= 1.26

Provides:       %{name} = %{version}-%{release}

################################################################################

%description
Tool for viewing JSON logs.

################################################################################

%prep
%setup -q

%build
if [[ ! -d "%{name}/vendor" ]] ; then
  echo -e "----\nThis package requires vendored dependencies\n----"
  exit 1
elif [[ -f "%{name}/%{name}" ]] ; then
  echo -e "----\nSources must not contain precompiled binaries\n----"
  exit 1
fi


pushd %{name}
  %{__make} %{?_smp_mflags} all
  cp LICENSE ..
popd

%install
rm -rf %{buildroot}

install -dm 755 %{buildroot}%{_bindir}
install -dm 755 %{buildroot}%{_mandir}/man1

install -pm 755 %{name}/%{name} %{buildroot}%{_bindir}/

./%{name}/%{name} --generate-man > %{buildroot}%{_mandir}/man1/%{name}.1

%clean
rm -rf %{buildroot}

%post
if [[ -d %{_sysconfdir}/bash_completion.d ]] ; then
  %{name} --completion=bash 1> %{_sysconfdir}/bash_completion.d/%{name} 2>/dev/null
fi

if [[ -d %{_datarootdir}/fish/vendor_completions.d ]] ; then
  %{name} --completion=fish 1> %{_datarootdir}/fish/vendor_completions.d/%{name}.fish 2>/dev/null
fi

if [[ -d %{_datadir}/zsh/site-functions ]] ; then
  %{name} --completion=zsh 1> %{_datadir}/zsh/site-functions/_%{name} 2>/dev/null
fi

%postun
if [[ $1 == 0 ]] ; then
  if [[ -f %{_sysconfdir}/bash_completion.d/%{name} ]] ; then
    rm -f %{_sysconfdir}/bash_completion.d/%{name} &>/dev/null || :
  fi

  if [[ -f %{_datarootdir}/fish/vendor_completions.d/%{name}.fish ]] ; then
    rm -f %{_datarootdir}/fish/vendor_completions.d/%{name}.fish &>/dev/null || :
  fi

  if [[ -f %{_datadir}/zsh/site-functions/_%{name} ]] ; then
    rm -f %{_datadir}/zsh/site-functions/_%{name} &>/dev/null || :
  fi
fi

################################################################################

%files
%defattr(-,root,root,-)
%doc LICENSE
%{_mandir}/man1/%{name}.1.*
%{_bindir}/%{name}

################################################################################

%changelog
* Mon Dec 14 2026 Anton Novojilov <andy@essentialkaos.com> - 0.6.0-0
- Added handling of log file rotation/truncation in follow mode
- Improved follow mode output to mark rotation and truncation with a separator
- Improved follow mode to wait for a recreated log file
- Fixed dropping of buffered lines when the log file is truncated

* Thu Dec 03 2026 Anton Novojilov <andy@essentialkaos.com> - 0.5.1-0
- Stop following log stream and exit on EOF
- Fixed bug with skipping last line in follow mode
- Dependencies update

* Wed May 06 2026 Anton Novojilov <andy@essentialkaos.com> - 0.5.0-0
- Migrated to ek.v14
- Dependencies update

* Mon Jan 19 2026 Anton Novojilov <andy@essentialkaos.com> - 0.4.1-0
- Dependencies update

* Mon Dec 08 2025 Anton Novojilov <andy@essentialkaos.com> - 0.4.0-0
- Added support of 'time' field for date/time
- Added option -t/--time for date/time layout customization
- Improved rendering of messages with newlines and tabs

* Mon Oct 13 2025 Anton Novojilov <andy@essentialkaos.com> - 0.3.1-0
- Use italic text for field name
- Dependencies update

* Tue Jun 17 2025 Anton Novojilov <andy@essentialkaos.com> - 0.3.0-0
- Fixed bug with parsing float numbers for filters
- Code refactoring
- Dependencies update

* Fri Apr 11 2025 Anton Novojilov <andy@essentialkaos.com> - 0.2.1-0
- Use pager by default
- Improved formatting in no color mode
- Improved usage info

* Thu Apr 10 2025 Anton Novojilov <andy@essentialkaos.com> - 0.2.0-0
- Added -f/--find option to highlight words in message text
- Printing non-JSON encoded data (can be disabled by option -S/--strict)
- Improved fields rendering
- UI improvements
- Fixed bug with rendering very long fields
