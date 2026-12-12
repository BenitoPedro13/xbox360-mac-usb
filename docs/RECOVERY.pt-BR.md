# Guia de emergência: desfazer a correção por kext e voltar o Mac ao normal

*English version: [RECOVERY.md](RECOVERY.md).*

Leia este guia **pelo celular ou por outro computador** se o Mac não estiver usável. As seções estão
em ordem, da mais simples à mais drástica. Pare na primeira que resolver.

---

## 0. Como o Mac estava antes (é para cá que você volta)

Registrado em 2026-12-12 no Mac onde a correção foi desenvolvida (MacBook Air M2, macOS 26.2 25C56).
No seu Mac, rode estes comandos e anote os resultados **antes** de mudar qualquer coisa:

| Item | Valor original |
|---|---|
| SIP (`csrutil status`) | `enabled` (ligado) |
| `boot-args` (`nvram boot-args`) | vazio, nenhum definido |
| Política de segurança de inicialização | **Segurança Total** (padrão de fábrica; confira e anote o que o Utilitário de Segurança de Inicialização mostra **antes** de mudar) |
| FileVault | ligado (o modo de recuperação vai pedir a senha do seu usuário) |
| Volumes | sistema `Macintosh HD`, dados `Macintosh HD - Data` |
| Extensões de terceiros | nenhuma |

O que a correção altera, e é só isso que você precisa desfazer:

1. Política de segurança → **Segurança Reduzida** + "permitir gerenciamento de extensões de kernel pelo usuário".
2. SIP → `csrutil enable --without kext` (ou `csrutil disable`, se o primeiro for recusado).
3. Arquivo `/Library/Extensions/X360DescriptorFix.kext` instalado e aprovado.

A extensão não tem código executável. É só um `Info.plist` que entrega ao macOS a "ficha"
(descritor de configuração) correta do controle, e só age quando o controle Kapbom
`045e:028e rev 0110` está plugado.

---

## Como entrar no modo de recuperação (você vai usar nas seções 2 a 4)

1. Desligue o Mac. Se ele estiver travado, segure o botão de ligar (Touch ID) por uns 10 s até apagar.
2. **Segure** o botão de ligar até aparecer "Carregando opções de inicialização".
3. Clique em **Opções** → **Continuar**. Escolha o seu usuário e digite a senha (o FileVault exige).
4. Na barra de menus, em **Utilitários**, ficam o **Terminal** e o **Utilitário de Segurança de Inicialização**.

---

## 1. O Mac liga normalmente e você só quer desfazer tudo

No Terminal do macOS normal:

```bash
sudo rm -rf /Library/Extensions/X360DescriptorFix.kext
```

Depois:

1. Reinicie e plugue o controle de novo. `./bin/x360pad -diagnose` deve voltar a mostrar o
   FIRMWARE BUG (a leitura de 9 bytes volta a dar 8). O `kmutil showloaded` não serve para conferir:
   ele nunca lista um kext sem código.
2. Entre no modo de recuperação → Terminal:
   ```bash
   csrutil enable
   ```
3. Ainda no modo de recuperação: Utilitários → Utilitário de Segurança de Inicialização → escolha o
   disco → Política de Segurança → **Segurança Total** → OK.
4. Reinicie. Confira no Terminal do macOS: `csrutil status` deve mostrar `enabled`.

---

## 2. O Mac não inicia, reinicia sozinho (kernel panic) ou trava na inicialização

**A saída mais simples é voltar para Segurança Total.** Na Segurança Total o Mac **não carrega
nenhuma extensão de terceiros**, então a nossa fica de fora automaticamente.

1. Entre no modo de recuperação (veja acima).
2. Utilitários → Utilitário de Segurança de Inicialização → disco → Política de Segurança →
   **Segurança Total** → OK.
3. Terminal → `csrutil enable`.
4. Reinicie normalmente.

Se o Mac voltou a funcionar, apague o arquivo pelo Terminal do macOS normal:
`sudo rm -rf /Library/Extensions/X360DescriptorFix.kext`.

### Alternativa: Modo Seguro

O Modo Seguro inicia o Mac sem extensões que não são da Apple.

1. Com o Mac desligado, **segure** o botão de ligar até "Carregando opções de inicialização".
2. Clique no disco **Macintosh HD**, **segure Shift** e clique em **Continuar no Modo Seguro**.
3. Já dentro do macOS, apague a extensão e siga a seção 1:
   ```bash
   sudo rm -rf /Library/Extensions/X360DescriptorFix.kext
   ```

---

## 3. Remover a extensão direto pelo modo de recuperação

Use esta seção se as anteriores não resolveram. No Terminal do modo de recuperação:

```bash
# Remove do "pacote auxiliar" do kernel TODAS as extensões de terceiros
kmutil trigger-panic-medic --volume-root "/Volumes/Macintosh HD"
```

Se o arquivo ainda existir no disco, apague também. Ele fica no volume de dados, e o modo de
recuperação pode exigir montar esse volume antes: Utilitários → Utilitário de Disco → selecione
"Macintosh HD - Data" → **Montar** (pede a senha).

```bash
ls /Volumes                       # confira os nomes dos volumes
rm -rf "/Volumes/Macintosh HD - Data/Library/Extensions/X360DescriptorFix.kext"
csrutil enable
```

Em seguida, coloque a política em **Segurança Total** (seção 2, passo 2) e reinicie.

---

## 4. Último recurso: nada acima funcionou

- **Reinstalar o macOS pelo modo de recuperação.** Em Opções, escolha **Reinstalar macOS**. Isso
  reinstala o sistema e **mantém seus arquivos e apps**. Depois, aplique a seção 1 para limpar a
  extensão e voltar a segurança.
- Se nem o modo de recuperação abre, o passo mais extremo é **reviver ou restaurar o firmware com
  outro Mac** (macOS 14 ou mais recente, cabo USB-C para USB-C, Mac com problema em modo DFU, e o
  Finder do outro Mac oferece "Reviver Mac" / "Restaurar Mac"). Guia oficial: "Como reviver ou
  restaurar o firmware do Mac", https://support.apple.com/pt-br/108900. Ou leve a uma assistência
  autorizada Apple.
  Isso não deveria ser necessário por causa de uma extensão sem código, mas fica anotado aqui.

---

## Por que o risco é baixo, mas não zero

- Não roda código nosso dentro do kernel. A extensão só reaproveita um mecanismo da Apple
  (`AppleUSBHostMergeProperties` + `kUSBDescriptorOverride`), que a própria Apple usa para corrigir
  um hub Bluetooth do Mac Pro. A evidência está em [KEXT-FIX.md](KEXT-FIX.md).
- Se falhar, o mais provável é o controle continuar sem funcionar, não o Mac quebrar.
- O risco de verdade é deixar a segurança reduzida por muito tempo: nesse estado, qualquer conta de
  administrador pode aprovar extensões de kernel. Se a correção não funcionar no seu controle, volte
  tudo (seção 1) no mesmo dia.
