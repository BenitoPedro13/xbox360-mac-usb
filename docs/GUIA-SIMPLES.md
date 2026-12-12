# Guia simples: testar a correção do controle (para ler no celular)

*Versão detalhada: [KEXT-FIX.md](KEXT-FIX.md) (inglês) e o guia de emergência
[RECOVERY.pt-BR.md](RECOVERY.pt-BR.md).*

## A ideia, em 3 frases

- O seu controle tem um defeito de fábrica: quando o Mac pergunta "quem é você?", ele responde
  pela metade, e o Mac desiste dele.
- A correção é um arquivo que entrega ao Mac a resposta certa, para ele nem precisar perguntar.
- Para o Mac aceitar esse arquivo, você precisa baixar um pouco a segurança dele. Isso se faz numa
  tela especial chamada **modo de recuperação**, e depois dá para voltar tudo ao normal.

Tempo total: uns 15 minutos, com 3 reinícios.

---

## Parte 1: baixar a segurança (no modo de recuperação)

1. **Desligue** o Mac.
2. **Aperte e segure** o botão de ligar (o do Touch ID) até aparecer "Carregando opções de
   inicialização". Pode soltar.
3. Clique em **Opções** e depois em **Continuar**.
4. Escolha o seu usuário e digite a sua senha.
5. No menu lá em cima, clique em **Utilitários** → **Utilitário de Segurança de Inicialização**.
6. Clique no disco **Macintosh HD** → **Política de Segurança...**
7. **Antes de mudar, anote o que está marcado.** Normalmente é "Segurança Total".
8. Marque **Segurança Reduzida** e, logo abaixo, a caixinha **"Permitir que o usuário gerencie
   extensões de kernel de desenvolvedores identificados"**. Clique em **OK** e digite a senha.
9. Agora, no menu **Utilitários** → **Terminal**, digite isto e aperte Enter:
   ```
   csrutil enable --without kext
   ```
   - Ele avisa que é uma "unsupported configuration" e pergunta se pode permitir extensões. Digite
     `y` e Enter, e depois a sua senha. Deve terminar com "System Integrity Protection is on" e
     "Restart the machine". Está certo assim.
   - Se der erro dizendo que não pode, digite `csrutil disable` e Enter.
10. No menu da maçã (), clique em **Reiniciar**.

---

## Parte 2: instalar a correção (no Mac normal)

1. Plugue o controle.
2. Abra o **Terminal** e cole estes comandos, **um de cada vez**, apertando Enter depois de cada um.
   Quando ele pedir a senha, digite a do Mac (as letras não aparecem enquanto você digita, é normal).
   ```
   cd ~/Documents/personal/xbox360-mac-usb
   ```
   ```
   make build && ./bin/x360pad -make-kext ./build
   ```
   Deve aparecer "Wrote ... X360DescriptorFix.kext".
   ```
   sudo cp -R build/X360DescriptorFix.kext /Library/Extensions/
   ```
   ```
   sudo chown -R root:wheel /Library/Extensions/X360DescriptorFix.kext
   ```
   ```
   sudo codesign --force -s - /Library/Extensions/X360DescriptorFix.kext
   ```
   ```
   sudo kmutil load -p /Library/Extensions/X360DescriptorFix.kext
   ```
   **Não pule o `codesign`.** Sem ele, o Mac ignora a correção em silêncio. Os dois últimos
   comandos não mostram nada na tela, e isso é normal.
3. **Não procure botão de "Permitir"** em Privacidade e Segurança: com a segurança no nível em que
   está, o Mac aprova a correção sozinho e o botão não aparece.
4. **Reinicie.** É na hora de ligar que o Mac monta a correção. Ele pode demorar um pouco mais e
   pedir para reiniciar de novo. Se pedir, reinicie.

---

## Parte 3: ver se funcionou

1. Depois de reiniciar, **desplugue e plugue de novo** o controle.
2. **Funcionou se** a luz do anel ficar acesa no quadrante do jogador 1, em vez de piscar e apagar.
3. Para confirmar, vá em **Ajustes do Sistema** → **Controles de Jogo**: o controle deve aparecer lá.
4. Se quiser o diagnóstico, no Terminal:
   ```
   cd ~/Documents/personal/xbox360-mac-usb && ./bin/x360pad -diagnose
   ```
   Deve dizer que o driver da Apple está rodando o controle, e a linha `wLength=9` deve dar
   **9 bytes** (antes dava 8).

**Se funcionou:** abra o BlueStacks e use o controle normalmente. Já funcionou assim no primeiro
teste (Kapbom KAP-360, MacBook Air M2, macOS 26.2).

**Se não funcionou:** volte tudo ao normal hoje mesmo (abaixo).

---

## Voltar tudo ao normal

1. No Terminal do Mac normal:
   ```
   sudo rm -rf /Library/Extensions/X360DescriptorFix.kext
   ```
2. Entre no modo de recuperação de novo (Parte 1, passos 1 a 4).
3. **Utilitários** → **Terminal** → digite `csrutil enable` e Enter.
4. **Utilitários** → **Utilitário de Segurança de Inicialização** → disco → **Política de
   Segurança...** → marque **Segurança Total** → OK.
5. Reinicie. Pronto, o Mac está como era antes.

---

## 🚨 Se o Mac não ligar direito ou ficar reiniciando sozinho

Calma: dá para resolver sem perder nada.

1. Desligue o Mac. Se estiver travado, segure o botão de ligar uns 10 segundos.
2. Entre no modo de recuperação (Parte 1, passos 1 a 4).
3. **Utilitário de Segurança de Inicialização** → marque **Segurança Total** → OK.
   Na Segurança Total o Mac **não carrega a correção**, então ele volta a ligar normal.
4. **Terminal** → `csrutil enable` → Enter.
5. Reinicie.

Se mesmo assim não resolver, siga o guia completo: [RECOVERY.pt-BR.md](RECOVERY.pt-BR.md).
