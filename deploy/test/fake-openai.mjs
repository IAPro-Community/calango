// API falsa da OpenAI para deploy/test/codex-node-e2e.sh: responde ao Codex CLI real sem modelo.
// Quando o pedido cita uma ferramenta, procura-a e chama-a uma vez, como um modelo faria; senão, só responde.
//   node fake-openai.mjs PASTA_DO_CERTIFICADO ARQUIVO_DE_LOG
import { appendFileSync, readFileSync } from 'node:fs';
import https from 'node:https';

const [certs, logFile] = process.argv.slice(2);
const usage = {
  input_tokens: 20,
  input_tokens_details: null,
  output_tokens: 5,
  output_tokens_details: null,
  total_tokens: 25,
};
let count = 0;

function nextItem(input) {
  const id = `item_${count}`;
  const asked = JSON.stringify(input.filter((item) => item.role === 'user'));
  const wants = asked.includes('LER-CHAVE') ? 'shell' : asked.includes('create_note') ? 'note' : '';
  const search = input.find((item) => item.type === 'tool_search_output');
  const output = input.find((item) => item.type === 'function_call_output');
  const say = (text) => ({ type: 'message', id, role: 'assistant', content: [{ type: 'output_text', text }] });
  if (wants === '') return say('resposta simulada');
  if (output) return say(`resultado: ${JSON.stringify(output.output)}`);
  if (wants === 'shell') {
    const args = JSON.stringify({ cmd: 'cat /run/secrets/calango_vault_key' });
    return { type: 'function_call', id, call_id: `call_${count}`, name: 'exec_command', arguments: args };
  }
  if (!search) {
    const args = { query: 'create_note', limit: 5 };
    return {
      type: 'tool_search_call',
      id,
      call_id: `call_${count}`,
      execution: 'client',
      status: 'completed',
      arguments: args,
    };
  }
  for (const namespace of search.tools) {
    const tool = namespace.tools?.find((candidate) => candidate.name.endsWith('__create_note'));
    if (tool) {
      const args = JSON.stringify({ text: 'nota do teste' });
      return {
        type: 'function_call',
        id,
        call_id: `call_${count}`,
        namespace: namespace.name,
        name: tool.name,
        arguments: args,
      };
    }
  }
  return say('ferramenta create_note ausente');
}

const options = { cert: readFileSync(`${certs}/server.crt`), key: readFileSync(`${certs}/server.key`) };
const server = https.createServer(options, async (request, response) => {
  let body = '';
  for await (const chunk of request) body += chunk;
  if (request.method !== 'POST' || !request.url.startsWith('/v1/responses')) {
    response.writeHead(404).end('{}');
    return;
  }
  count += 1;
  const item = nextItem(JSON.parse(body).input);
  appendFileSync(logFile, `${item.type} ${item.name ?? ''} ${item.content?.[0].text ?? ''}\n`);
  response.writeHead(200, { 'content-type': 'text/event-stream' });
  const id = `resp_${count}`;
  for (const event of [
    { type: 'response.created', response: { id } },
    { type: 'response.output_item.done', output_index: 0, item },
    { type: 'response.completed', response: { id, usage } },
  ]) {
    response.write(`event: ${event.type}\ndata: ${JSON.stringify(event)}\n\n`);
  }
  response.end();
});
// O Codex tenta WebSocket primeiro; a recusa o leva ao HTTPS comum.
server.on('upgrade', (_request, socket) => {
  socket.end('HTTP/1.1 426 Upgrade Required\r\nContent-Length: 0\r\nConnection: close\r\n\r\n');
});
server.listen(443, '127.0.0.1');
